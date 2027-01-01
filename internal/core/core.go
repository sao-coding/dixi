package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// Core 是一個資料夾裡的所有資料。
//
// 有三把鎖，要一起拿的時候照 work、data、mu 的順序。畫面只會等 mu，所以拿著 mu 的時候不能做很久的事。
type Core struct {
	Dir string // 打開之後不會再變

	work sync.Mutex // 一次只做一件很花時間的計算，記憶體裡才不會同時有好幾份紀錄

	data   sync.Mutex // 資料庫，和從裡面讀出來的東西
	db     *store.DB
	over   bool          // 不再打開，見 Quit
	lib    *chat.Library // 讀過就留著，人物有變才重讀。讀好之後不會再改，拿到的人可以放開鎖慢慢算
	libGen int           // lib 是哪一次的內容
	used   time.Time     // 上次用到 lib 的時候
	idle   *time.Timer   // 太久沒用就放掉 lib，見 rest
	pool   struct {
		key      string
		train    []tone.Pair
		valid    []tone.Pair
		test     []tone.Pair
		index    *voice.Index
		shape    tone.Shape
		hasShape bool
	}

	review sync.Mutex // 一次只算一份回顧。要在 data 之前拿
	warm   warming

	mu    sync.Mutex // 設定和進度檔
	set   Settings
	use   string            // 這次執行指定的 AI，不存進設定
	gen   int               // 改到紀錄或會影響紀錄的設定就加一，舊的 lib 不能再用
	epoch map[string]int    // 每一份進度因為合併、拆開搬動過幾次
	into  map[string]string // 併到別人那裡的帳號
}

// Open 打開資料夾。設定壞掉時照樣能用，err 只是要告訴使用者。
func Open(dir string) (*Core, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &Core{Dir: dir, epoch: map[string]int{}}
	err := readJSON(filepath.Join(dir, "settings.json"), &c.set)
	return c, err
}

// Close 放開資料庫。之後再用會自己打開。
func (c *Core) Close() {
	c.warm.stop() // 等它停好，不然會又把資料庫打開
	c.data.Lock()
	defer c.data.Unlock()
	if c.idle != nil {
		c.idle.Stop()
	}
	c.shut()
}

// Quit 是 Dixi 要結束了。還在背景排隊的工作不能又把資料庫打開，拿到的是 context.Canceled。
func (c *Core) Quit() {
	c.data.Lock()
	c.over = true
	c.data.Unlock()
	c.Close()
}

func (c *Core) shut() {
	if c.db != nil {
		c.db.Close()
		c.db = nil
	}
}

// open 要用到才打開資料庫。呼叫的人要先拿著 data。
func (c *Core) open() (*store.DB, error) {
	if c.over {
		return nil, context.Canceled
	}
	if c.db == nil {
		db, err := store.Open(filepath.Join(c.Dir, "dixi.db"))
		if err != nil {
			return nil, err
		}
		c.db = db
	}
	return c.db, nil
}

func (c *Core) Settings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.set
	if c.use != "" {
		s.AI = c.use
	}
	return s
}

// UseAI 讓這次執行改用另一個 AI，設定檔不變。
func (c *Core) UseAI(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.use = id
}

func (c *Core) SetSettings(fn func(*Settings)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(&c.set)
	return c.keep()
}

// keep 存設定。呼叫的人要先拿著 mu。
func (c *Core) keep() error { return writeJSON(filepath.Join(c.Dir, "settings.json"), c.set) }

// Folder 是資料現在放在哪裡。
func (c *Core) Folder() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Dir
}

// ---------- 進度 ----------

func (c *Core) file(kind, target string) string {
	if target != "" {
		kind += "-" + target
	}
	return filepath.Join(c.Dir, kind+".json")
}

// Load 讀出一個人的進度；target 空的是自己。
func (c *Core) Load(target string) (*State, []tone.Dot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := &State{}
	if err := readJSON(c.file("state", target), s); err != nil {
		return &State{Target: target, epoch: c.epoch[target]}, nil, err
	}
	s.Target, s.epoch = target, c.epoch[target]
	c.carry(s)
	// 算法改了，而且還沒做出成品：直接用新的重挑對話
	s.Fresh = s.Skill == "" && s.Result != nil && s.Result.Stats.Version != tone.StatsVersion
	var dots []tone.Dot
	if s.Result != nil {
		if err := readJSON(c.file("dots", target), &dots); err != nil {
			dots = nil
		}
	}
	return s, dots, nil
}

func (c *Core) Save(s *State) error {
	s.sync()
	b, err := json.Marshal(s) // 先弄好再拿鎖，畫面才不用等
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.epoch != c.epoch[s.Target] { // 存下去會蓋掉剛剛併過來的那一份
		return ErrMoved
	}
	return write(c.file("state", s.Target), b)
}

func (c *Core) SaveDots(target string, dots []tone.Dot) error {
	b, err := json.Marshal(dots)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return write(c.file("dots", target), b)
}

// Targets 是做過的其他人。
func (c *Core) Targets() (out []State) {
	c.mu.Lock()
	fs, _ := filepath.Glob(filepath.Join(c.Dir, "state-*.json"))
	var bs [][]byte
	for _, f := range fs {
		if b, err := os.ReadFile(f); err == nil {
			bs = append(bs, b)
		}
	}
	c.mu.Unlock()
	for _, b := range bs { // 一份好幾 MB，解開很慢，不要拿著鎖
		var s struct{ Target, Name, Skill string }
		if json.Unmarshal(b, &s) == nil && s.Target != "" {
			out = append(out, State{Target: s.Target, Name: s.Name, Skill: s.Skill})
		}
	}
	return out
}

// Drop 刪掉模仿某個人的進度。
func (c *Core) Drop(target string) error {
	if target == "" {
		return errors.New("不能刪掉自己的進度")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return errors.Join(gone(c.file("state", target)), gone(c.file("dots", target)))
}

func gone(f string) error {
	if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ---------- 聊天紀錄 ----------

// Block 占住聊天紀錄，要用的人都得等 free。給畫面的測試模擬「還在讀」。
func (c *Core) Block() (free func()) {
	c.data.Lock()
	return c.data.Unlock
}

// restAfter 是多久沒用到聊天紀錄就放掉。幾十萬則要佔一百多 MB，重讀只要一兩秒。
const restAfter = 5 * time.Minute

// touch 記下剛剛用到了紀錄。呼叫的人要先拿著 data。
func (c *Core) touch() {
	c.used = time.Now()
	if c.idle == nil {
		c.idle = time.AfterFunc(restAfter, c.rest)
	} else {
		c.idle.Reset(restAfter)
	}
}

// rest 放掉太久沒用的紀錄，下次要用再讀。內容沒變，所以 gen 不動，算好的回顧也都還能用。
func (c *Core) rest() {
	if !c.work.TryLock() { // 還在算
		c.data.Lock()
		c.idle.Reset(restAfter)
		c.data.Unlock()
		return
	}
	defer c.work.Unlock()
	c.data.Lock()
	defer c.data.Unlock()
	if c.lib == nil {
		return
	}
	if left := restAfter - time.Since(c.used); left > 0 { // 等鎖的時候又有人用了
		c.idle.Reset(left)
		return
	}
	c.drop()
	debug.FreeOSMemory()
}

// library 是現在的聊天紀錄。呼叫的人要先拿著 data。
func (c *Core) library() (*chat.Library, error) {
	c.touch()
	c.mu.Lock()
	set, gen := c.set, c.gen
	c.mu.Unlock()
	if c.lib != nil && c.libGen == gen {
		return c.lib, nil
	}
	c.drop()
	db, err := c.open()
	if err != nil {
		return nil, err
	}
	lib, err := db.Library(set.Mine(), set.Mute)
	if err != nil {
		return nil, err
	}
	if !set.Paired { // 剛匯入，或第一次用會自動合併的版本
		n, err := c.pair(db, lib, set)
		if err != nil {
			log.Print(err) // 沒合成就跟以前一樣，下次再試
		} else {
			c.mu.Lock()
			if c.gen == gen {
				c.set.Paired = true
				err = c.keep()
			}
			c.mu.Unlock()
		}
		if n > 0 {
			lib = nil // 舊的先放掉
			if lib, err = db.Library(set.Mine(), set.Mute); err != nil {
				return nil, err
			}
		}
	}
	c.mu.Lock()
	if c.gen == gen && c.set.learn(lib) {
		if err := c.keep(); err != nil {
			log.Print(err) // 沒記到就跟以前一樣用名字認
		}
	}
	c.mu.Unlock()
	c.lib, c.libGen = lib, gen
	debug.FreeOSMemory() // 讀的過程丟掉的跟留下來的差不多多
	return lib, nil
}

// drop 放掉讀出來的紀錄。呼叫的人要先拿著 data。
func (c *Core) drop() {
	c.lib = nil
	c.pool.key, c.pool.train, c.pool.valid, c.pool.test, c.pool.index = "", nil, nil, nil, nil
	c.pool.shape, c.pool.hasShape = tone.Shape{}, false
}

// stale 讓讀出來的紀錄作廢。呼叫的人要先拿著 data；正在算的人算完會發現，再重算一次。
func (c *Core) stale() {
	c.drop()
	c.mu.Lock()
	c.gen++
	c.mu.Unlock()
}

// snapshot 拿一份紀錄，放開鎖之後還是可以用。gen 用來確認算完的時候有沒有過時。
func (c *Core) snapshot() (*chat.Library, int, error) {
	c.data.Lock()
	defer c.data.Unlock()
	lib, err := c.library()
	return lib, c.libGen, err
}

// Empty 是資料庫裡還沒有任何訊息。
func (c *Core) Empty() bool {
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	return err == nil && db.Empty()
}

// Import 讀進匯出檔。重複的訊息只留一份。
func (c *Core) Import(paths []string, progress func(float64)) (store.Report, error) {
	raw, err := chat.Read(paths, progress)
	if err != nil {
		return store.Report{}, err
	}
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	if err != nil {
		return store.Report{}, err
	}
	had := map[string]bool{}
	if err := db.Full(func(x *chat.Conv) bool { had[x.Source] = true; return false }, nil); err != nil {
		return store.Report{}, err
	}
	if err := c.SetSettings(func(s *Settings) { s.self(raw); s.told(raw, had) }); err != nil {
		return store.Report{}, err
	}
	again, maybe, err := c.reconcile(db, raw)
	if err != nil {
		return store.Report{}, err
	}
	raw.Settle(c.Settings().Mine())
	if err := c.SetSettings(func(s *Settings) {
		s.Paired = false
		for _, x := range maybe {
			if !slices.Contains(s.Maybe, x) {
				s.Maybe = append(slices.Clone(s.Maybe), x)
			}
		}
	}); err != nil {
		return store.Report{}, err
	}
	c.stale()
	r, err := db.Put(raw, paths)
	r.Repeated, r.Bad = r.Repeated+again, raw.Bad
	return r, err
}

// SetMe 指定某個平台上哪個是你。
func (c *Core) SetMe(source, name string) error {
	return c.SetSettings(func(s *Settings) {
		c.gen++ // 跟設定一起換，不會有人拿到新設定配舊紀錄
		s.Paired = false
		m := map[string]string{source: name}
		for k, v := range s.Me {
			if k != source {
				m[k] = v
			}
		}
		s.Me = m
		s.MeID = maps.Clone(s.MeID)
		delete(s.MeID, source) // 讀紀錄時會重新認，見 learn
	})
}

func (s *State) options() tone.Options {
	o := tone.Options{SkipPeople: s.SkipPeople, SkipPairs: s.SkipPairs, Pins: s.Pins, Asked: s.asked()}
	if s.Result != nil && !s.Fresh {
		for _, p := range s.Result.Examples {
			o.Examples = append(o.Examples, p.ID)
		}
		for _, t := range s.Result.Writing.Tellings {
			o.Tellings = append(o.Tellings, t.ID)
		}
		for _, p := range s.Result.Questions {
			if !s.newBatch {
				o.Questions = append(o.Questions, p.ID)
			}
		}
	}
	return o
}

// view 是從這個人的角度看的聊天紀錄。呼叫的人要先拿著 data。
func (c *Core) view(target string) (*chat.Library, error) {
	lib, err := c.library()
	if err != nil || target == "" {
		return lib, err
	}
	return lib.As(target), nil
}

// catchUp 把以前略過的 Discord 對話和頻道名稱補進來。原始檔搬走了就算了，其他的照樣能用。
func (c *Core) catchUp(paths []string) {
	c.data.Lock()
	db, err := c.open()
	behind := err == nil && db.Behind()
	c.data.Unlock()
	if !behind {
		return
	}
	var have []string
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil && strings.Contains(strings.ToLower(filepath.Base(p)), "discord") {
			have = append(have, p)
		}
	}
	if len(have) > 0 {
		_, err := c.Import(have, nil)
		if err == nil {
			err = c.change((*store.DB).CaughtUp)
		}
		if err != nil {
			log.Print(err)
		}
	}
}

// thrifty 讓接下來很花記憶體的計算勤一點回收，做完把空出來的還給系統。
// Go 平常會等用量變兩倍才回收，也不急著還：真正在用的不到 200 MB，工作管理員卻看到一兩 GB。
// 呼叫的人要先拿著 work，才不會兩個一起改。
func thrifty() (done func()) {
	old := debug.SetGCPercent(40)
	return func() {
		debug.SetGCPercent(old)
		debug.FreeOSMemory()
	}
}

// Analyze 重新算一次。之前挑到的對話還在就繼續用，猜過的題目才對得起來。
// 計算要好幾秒，不拿著 data 和 mu，畫面和其他事才不用等。算到一半紀錄或範圍變了，就丟掉重算。
func (c *Core) Analyze(s *State) (*tone.Result, error) {
	c.catchUp(s.Paths)
	c.work.Lock()
	defer c.work.Unlock()
	defer thrifty()()
	for {
		lib, gen, err := c.snapshot()
		if err != nil {
			return nil, err
		}
		if c.Stale(s) { // 讀紀錄時自動合併了
			return nil, ErrMoved
		}
		if s.Target != "" {
			lib = lib.As(s.Target)
		}
		now := *s
		c.Carry(&now)
		o := now.options()
		set := c.Settings()
		set.when(&o, s.Target)
		set.tags(&o)
		r, err := tone.Analyze(lib, o)
		c.mu.Lock()
		same := c.gen == gen && c.set.yearKey() == set.yearKey()
		c.mu.Unlock()
		if same {
			return r, err
		}
	}
}

// pairs 找出所有能用的對話，同樣的條件只算一次。呼叫的人要先拿著 data。
func (c *Core) pairs(s *State) error {
	lib, err := c.library()
	if err != nil {
		return err
	}
	now, set := *s, c.Settings()
	c.Carry(&now)
	o := now.options()
	key := fmt.Sprintf("%s|%v|%v|%s|%s|%v|%v|%v", now.Target, now.SkipPeople, now.SkipPairs, set.yearKey(), set.tagKey(), now.asked(), o.Pins, o.Examples) // map 印出來會照鍵排序
	if c.pool.key == key {
		return nil
	}
	if now.Target != "" {
		lib = lib.As(now.Target)
	}
	set.when(&o, now.Target)
	c.Settings().tags(&o)
	sp := tone.Pairs(lib, o)
	c.pool.train, c.pool.valid, c.pool.test = sp.Train, sp.Valid, sp.Test
	c.pool.key, c.pool.index = key, nil
	c.pool.shape, c.pool.hasShape = tone.Shape{}, false
	return nil
}

// Shape 回傳用學習那份往來算出來的回覆形狀表，跟 pool 一起快取。
func (c *Core) Shape(s *State) (tone.Shape, error) {
	c.data.Lock()
	defer c.data.Unlock()
	if err := c.pairs(s); err != nil {
		return tone.Shape{}, err
	}
	if !c.pool.hasShape {
		c.pool.shape = tone.ShapeOf(c.pool.train)
		c.pool.hasShape = true
	}
	sh := c.pool.shape
	if sh.ByRel != nil {
		sh.ByRel = maps.Clone(sh.ByRel)
	}
	return sh, nil
}

// Valid 回傳驗證用的對話（不給 AI 當範例，也不進考試）。
func (c *Core) Valid(s *State) ([]tone.Pair, error) {
	c.data.Lock()
	defer c.data.Unlock()
	if err := c.pairs(s); err != nil {
		return nil, err
	}
	return slices.Clone(c.pool.valid), nil
}

// Search 在所有能給 AI 學的對話裡找，拿來自己加範例。
func (c *Core) Search(s *State, q string, n int) ([]tone.Pair, error) {
	c.data.Lock()
	defer c.data.Unlock()
	if err := c.pairs(s); err != nil {
		return nil, err
	}
	ps := voice.Search(c.pool.train, q, n)
	for i := range ps {
		ps[i].Fill()
	}
	return ps, nil
}

// Recall 找出對方說類似的話時以前怎麼回，並混入同一種關係裡隨機挑的平常往來。
// 隨機種子取自 they 的內容雜湊，所以同一句重算會拿到一樣的結果。
func (c *Core) Recall(s *State, they, rel string, near, plain int) (like, calm []tone.Pair, err error) {
	c.data.Lock()
	defer c.data.Unlock()
	if err := c.pairs(s); err != nil {
		return nil, nil, err
	}
	if c.pool.index == nil {
		c.pool.index = voice.NewIndex(c.pool.train)
	}
	like, calm = c.pool.index.MixSplit(they, rel, near, plain, voice.Seed(they))
	return like, calm, nil
}

// ---------- 人物 ----------

func (c *Core) People() ([]store.Person, error) {
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	if err != nil {
		return nil, err
	}
	return db.People()
}

func (c *Core) Imports() ([]store.Import, error) {
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	if err != nil {
		return nil, err
	}
	return db.Imports()
}

func (c *Core) change(fn func(*store.DB) error) error {
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	if err != nil {
		return err
	}
	c.stale()
	return fn(db)
}

func (c *Core) Tag(person, relation string) error {
	return c.change(func(db *store.DB) error { return db.Tag(person, relation) })
}

// Forget 從 Dixi 刪掉一個人的所有對話，連模仿他的進度也刪。原本的匯出檔不動。
func (c *Core) Forget(person string) (n int, err error) {
	err = c.change(func(db *store.DB) error { n, err = db.Forget(person); return err })
	if err == nil {
		err = c.Drop(person)
	}
	return n, err
}

// Without 是把某個人從進度裡拿掉。做好的成品不會變。
func (s *State) Without(person string) {
	if s.Result == nil {
		return
	}
	r := *s.Result
	is := func(p tone.Pair) bool { return p.PartnerID == person }
	r.Examples = slices.DeleteFunc(slices.Clone(r.Examples), is)
	r.Questions = slices.DeleteFunc(slices.Clone(r.Questions), is)
	r.Writing.Tellings = slices.DeleteFunc(slices.Clone(r.Writing.Tellings), func(t tone.Telling) bool { return t.PartnerID == person })
	s.Result = &r
}

// ours 是 Dixi 放在資料夾裡的檔案。
func (c *Core) ours() (out []string) {
	for _, p := range []string{"state*.json*", "dots*.json*", "settings.json*", "dixi.db*"} {
		fs, _ := filepath.Glob(filepath.Join(c.Dir, p))
		out = append(out, fs...)
	}
	return out
}

// Wipe 刪掉所有資料，回到剛裝好的樣子。原本的匯出檔不動。
func (c *Core) Wipe() error {
	c.data.Lock()
	defer c.data.Unlock()
	c.shut()
	c.stale()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.set, c.into = Settings{}, nil
	var errs []error
	for _, f := range c.ours() {
		errs = append(errs, gone(f))
	}
	return errors.Join(errs...)
}

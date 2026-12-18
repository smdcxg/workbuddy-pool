// Package store 把号池的本地状态收敛到一个 SQLite 库（pool.db）：
// 账号、签到/领取记录、设置、按天用量与最近请求日志都在同一张库里，
// 写操作走事务，避免原来十来个 JSON 文件各自为政带来的不一致。
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const dbName = "pool.db"

// Store 是本地状态库句柄；所有方法都是并发安全的。
type Store struct {
	db  *sql.DB
	dir string
}

// Open 打开（必要时创建）数据目录下的 pool.db 并完成建表。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, dbName)
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// 单连接串行化：写入量很小（每请求一条用量），换取不会撞 SQLITE_BUSY。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db, dir: dir}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Dir 返回数据目录。
func (s *Store) Dir() string { return s.dir }

// Path 返回状态库文件路径。
func (s *Store) Path() string { return filepath.Join(s.dir, dbName) }

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS accounts (
	platform TEXT NOT NULL,
	id       TEXT NOT NULL,
	pos      INTEGER NOT NULL,
	data     TEXT NOT NULL,
	PRIMARY KEY (platform, id)
);
CREATE INDEX IF NOT EXISTS idx_accounts_pos ON accounts(platform, pos);

CREATE TABLE IF NOT EXISTS claims (
	platform   TEXT NOT NULL,
	account_id TEXT NOT NULL,
	data       TEXT NOT NULL,
	PRIMARY KEY (platform, account_id)
);

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS usage_daily (
	day        TEXT NOT NULL,
	bucket     TEXT NOT NULL,
	requests   INTEGER NOT NULL DEFAULT 0,
	prompt     INTEGER NOT NULL DEFAULT 0,
	completion INTEGER NOT NULL DEFAULT 0,
	estimated  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (day, bucket)
);
CREATE INDEX IF NOT EXISTS idx_usage_day ON usage_daily(day);

CREATE TABLE IF NOT EXISTS requests (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	at          INTEGER NOT NULL,
	model       TEXT NOT NULL DEFAULT '',
	native      TEXT NOT NULL DEFAULT '',
	platform    TEXT NOT NULL DEFAULT '',
	account     TEXT NOT NULL DEFAULT '',
	status      INTEGER NOT NULL DEFAULT 0,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	prompt      INTEGER NOT NULL DEFAULT 0,
	completion  INTEGER NOT NULL DEFAULT 0,
	total       INTEGER NOT NULL DEFAULT 0,
	estimated   INTEGER NOT NULL DEFAULT 0,
	stream      INTEGER NOT NULL DEFAULT 0,
	err         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_requests_at ON requests(at DESC);

CREATE TABLE IF NOT EXISTS request_details (
	request_id INTEGER PRIMARY KEY,
	req_text   TEXT NOT NULL DEFAULT '',
	req_size   INTEGER NOT NULL DEFAULT 0,
	req_trunc  INTEGER NOT NULL DEFAULT 0,
	resp_text  TEXT NOT NULL DEFAULT '',
	resp_size  INTEGER NOT NULL DEFAULT 0,
	resp_trunc INTEGER NOT NULL DEFAULT 0,
	resp_kind  TEXT NOT NULL DEFAULT ''
);
`

func (s *Store) migrate() error {
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("建表失败: %w", err)
	}
	return nil
}

// Tx 在一个事务里执行 fn；fn 返回错误则整体回滚。
func (s *Store) Tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Row 是账号表的一行：ID 做主键，Data 是该平台账号结构体的原始 JSON。
type Row struct {
	ID   string
	Data []byte
}

// Accounts 按原顺序返回某平台的全部账号。
func (s *Store) Accounts(platform string) ([]Row, error) {
	rows, err := s.db.Query(`SELECT id, data FROM accounts WHERE platform = ? ORDER BY pos`, platform)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		var data string
		if err := rows.Scan(&r.ID, &data); err != nil {
			return nil, err
		}
		r.Data = []byte(data)
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveAccounts 用 rows 整体覆盖某平台账号（保持给定顺序）。
func (s *Store) SaveAccounts(platform string, rows []Row) error {
	return s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM accounts WHERE platform = ?`, platform); err != nil {
			return err
		}
		stmt, err := tx.Prepare(`INSERT INTO accounts(platform, id, pos, data) VALUES(?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for i, r := range rows {
			if _, err := stmt.Exec(platform, r.ID, i, string(r.Data)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Claims 返回某平台的领取/签到记录（账号 ID → 原始 JSON）。
func (s *Store) Claims(platform string) (map[string][]byte, error) {
	rows, err := s.db.Query(`SELECT account_id, data FROM claims WHERE platform = ?`, platform)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		out[id] = []byte(data)
	}
	return out, rows.Err()
}

// SaveClaims 整体覆盖某平台的领取/签到记录。
func (s *Store) SaveClaims(platform string, rows map[string][]byte) error {
	return s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM claims WHERE platform = ?`, platform); err != nil {
			return err
		}
		stmt, err := tx.Prepare(`INSERT INTO claims(platform, account_id, data) VALUES(?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for id, data := range rows {
			if _, err := stmt.Exec(platform, id, string(data)); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteAccount 事务内删除账号及其领取记录。
func (s *Store) DeleteAccount(platform, id string) error {
	return s.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM accounts WHERE platform = ? AND id = ?`, platform, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM claims WHERE platform = ? AND account_id = ?`, platform, id)
		return err
	})
}

// Setting 读取设置项原始 JSON。
func (s *Store) Setting(key string) ([]byte, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return []byte(v), true, nil
}

// SetSetting 写入设置项（v 会被序列化成 JSON）。
func (s *Store) SetSetting(key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(raw))
	return err
}

// SettingInto 读取设置项并反序列化到 v；返回是否存在。
func (s *Store) SettingInto(key string, v any) (bool, error) {
	raw, ok, err := s.Setting(key)
	if err != nil || !ok {
		return false, err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return false, err
	}
	return true, nil
}

// Bucket 是「日期 × 平台|模型」维度的 token 用量。
type Bucket struct {
	Requests   int64 `json:"requests"`
	Prompt     int64 `json:"promptTokens"`
	Completion int64 `json:"completionTokens"`
	Estimated  bool  `json:"estimated"`
}

// AddUsage 把一次请求的用量累加到对应桶里（不存在则新建）。
func (s *Store) AddUsage(day, bucket string, b Bucket) error {
	_, err := s.db.Exec(
		`INSERT INTO usage_daily(day, bucket, requests, prompt, completion, estimated)
		 VALUES(?, ?, ?, ?, ?, ?)
		 ON CONFLICT(day, bucket) DO UPDATE SET
		   requests   = requests + excluded.requests,
		   prompt     = prompt + excluded.prompt,
		   completion = completion + excluded.completion,
		   estimated  = MAX(estimated, excluded.estimated)`,
		day, bucket, b.Requests, b.Prompt, b.Completion, boolToInt(b.Estimated))
	return err
}

// Usage 返回 sinceDay（含）之后的全部用量：日期 → 桶键 → 用量。
func (s *Store) Usage(sinceDay string) (map[string]map[string]Bucket, error) {
	rows, err := s.db.Query(
		`SELECT day, bucket, requests, prompt, completion, estimated
		 FROM usage_daily WHERE day >= ?`, sinceDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]Bucket{}
	for rows.Next() {
		var day, bucket string
		var b Bucket
		var est int
		if err := rows.Scan(&day, &bucket, &b.Requests, &b.Prompt, &b.Completion, &est); err != nil {
			return nil, err
		}
		b.Estimated = est != 0
		m := out[day]
		if m == nil {
			m = map[string]Bucket{}
			out[day] = m
		}
		m[bucket] = b
	}
	return out, rows.Err()
}

// PruneUsage 删除 beforeDay（不含）之前的用量。
func (s *Store) PruneUsage(beforeDay string) error {
	_, err := s.db.Exec(`DELETE FROM usage_daily WHERE day < ?`, beforeDay)
	return err
}

// Request 是一次网关请求的日志条目。
type Request struct {
	ID         int64
	At         time.Time
	Model      string
	Native     string
	Platform   string
	Account    string
	Status     int
	DurationMs int64
	Prompt     int
	Completion int
	Total      int
	Estimated  bool
	Stream     bool
	Err        string

	// 以下为附带的请求/响应正文，只在按 ID 查详情时填充。
	ReqText   string
	ReqSize   int
	ReqTrunc  bool
	RespText  string
	RespSize  int
	RespTrunc bool
	RespKind  string
}

// AddRequest 追加一条请求日志（含可选正文），并只保留最近 keep 条。
func (s *Store) AddRequest(r Request, keep int) error {
	return s.Tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			`INSERT INTO requests(at, model, native, platform, account, status, duration_ms,
			   prompt, completion, total, estimated, stream, err)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.At.UnixMilli(), r.Model, r.Native, r.Platform, r.Account, r.Status, r.DurationMs,
			r.Prompt, r.Completion, r.Total, boolToInt(r.Estimated), boolToInt(r.Stream), r.Err)
		if err != nil {
			return err
		}
		if r.ReqText != "" || r.RespText != "" || r.ReqSize > 0 || r.RespSize > 0 {
			id, _ := res.LastInsertId()
			if _, err := tx.Exec(
				`INSERT OR REPLACE INTO request_details(request_id, req_text, req_size, req_trunc,
				   resp_text, resp_size, resp_trunc, resp_kind)
				 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
				id, r.ReqText, r.ReqSize, boolToInt(r.ReqTrunc),
				r.RespText, r.RespSize, boolToInt(r.RespTrunc), r.RespKind); err != nil {
				return err
			}
		}
		if keep <= 0 {
			return nil
		}
		if _, err := tx.Exec(
			`DELETE FROM requests WHERE id NOT IN (SELECT id FROM requests ORDER BY id DESC LIMIT ?)`, keep); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM request_details WHERE request_id NOT IN (SELECT id FROM requests)`)
		return err
	})
}

// RecentRequests 按时间倒序返回最近 limit 条请求日志（不含正文）。
func (s *Store) RecentRequests(limit int) ([]Request, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, at, model, native, platform, account, status, duration_ms,
		        prompt, completion, total, estimated, stream, err
		 FROM requests ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		var r Request
		var at int64
		var est, stream int
		if err := rows.Scan(&r.ID, &at, &r.Model, &r.Native, &r.Platform, &r.Account, &r.Status,
			&r.DurationMs, &r.Prompt, &r.Completion, &r.Total, &est, &stream, &r.Err); err != nil {
			return nil, err
		}
		r.At = time.UnixMilli(at)
		r.Estimated = est != 0
		r.Stream = stream != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// RequestDetail 读取单条请求日志及其附带的请求/响应正文；不存在时返回 (nil, nil)。
func (s *Store) RequestDetail(id int64) (*Request, error) {
	var r Request
	var at int64
	var est, stream, reqTrunc, respTrunc int
	err := s.db.QueryRow(
		`SELECT r.id, r.at, r.model, r.native, r.platform, r.account, r.status, r.duration_ms,
		        r.prompt, r.completion, r.total, r.estimated, r.stream, r.err,
		        COALESCE(d.req_text, ''), COALESCE(d.req_size, 0), COALESCE(d.req_trunc, 0),
		        COALESCE(d.resp_text, ''), COALESCE(d.resp_size, 0), COALESCE(d.resp_trunc, 0),
		        COALESCE(d.resp_kind, '')
		 FROM requests r LEFT JOIN request_details d ON d.request_id = r.id
		 WHERE r.id = ?`, id).Scan(
		&r.ID, &at, &r.Model, &r.Native, &r.Platform, &r.Account, &r.Status, &r.DurationMs,
		&r.Prompt, &r.Completion, &r.Total, &est, &stream, &r.Err,
		&r.ReqText, &r.ReqSize, &reqTrunc, &r.RespText, &r.RespSize, &respTrunc, &r.RespKind)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.At = time.UnixMilli(at)
	r.Estimated = est != 0
	r.Stream = stream != 0
	r.ReqTrunc = reqTrunc != 0
	r.RespTrunc = respTrunc != 0
	return &r, nil
}

// ClearRequests 清空请求日志及其正文。
func (s *Store) ClearRequests() error {
	if _, err := s.db.Exec(`DELETE FROM request_details`); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM requests`)
	return err
}

// ImportOnce 在 key 尚未标记时执行一次旧数据导入；成功后打标记，之后不再重复。
// fn 返回 nil 表示「已导入」或「确认没有旧数据」，两种情况都会打标记。
func (s *Store) ImportOnce(key string, fn func() error) error {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, "legacy:"+key).Scan(&v)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO meta(key, value) VALUES(?, ?)`, "legacy:"+key, time.Now().Format(time.RFC3339))
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

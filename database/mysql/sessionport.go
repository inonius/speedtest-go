package mysql

import (
	"database/sql"
	"fmt"
	"regexp"
	"time"

	"github.com/librespeed/speedtest/database/schema"
)

// "table" または "database.table"
var tableNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)?$`)

type SessionPorts struct {
	db   *sql.DB
	stmt string
}

// openForTable は，設定で指定されたテーブル名を確かめてから接続する
func openForTable(hostname, username, password, database, table string) (*sql.DB, error) {
	if !tableNamePattern.MatchString(table) {
		return nil, fmt.Errorf("invalid table name: %q", table)
	}
	conn, err := sql.Open("mysql", fmt.Sprintf(connectionStringTemplate, username, password, hostname, database))
	if err != nil {
		return nil, err
	}
	conn.SetConnMaxLifetime(3 * time.Minute)
	return conn, nil
}

func OpenSessionPorts(hostname, username, password, database, table string) (*SessionPorts, error) {
	conn, err := openForTable(hostname, username, password, database, table)
	if err != nil {
		return nil, err
	}
	return &SessionPorts{
		db:   conn,
		stmt: "INSERT INTO " + table + " (recorded_ts_msec, session_uuid, client_ip, client_port, endpoint) VALUES (?, ?, ?, ?, ?)",
	}, nil
}

func (s *SessionPorts) Insert(p schema.SessionPort) error {
	_, err := s.db.Exec(s.stmt, p.RecordedAt.UnixNano()/int64(time.Millisecond), p.SessionUUID, p.ClientIP, p.ClientPort, p.Endpoint)
	return err
}

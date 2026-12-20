package results

import (
	"encoding/json"
	"regexp"

	log "github.com/sirupsen/logrus"

	"github.com/librespeed/speedtest/config"
	"github.com/librespeed/speedtest/database"
	"github.com/librespeed/speedtest/database/mysql"
	"github.com/librespeed/speedtest/database/schema"
)

// inonius: 結果の画像に載せる，v3backendが持つ情報 (パケロス率，hop数，ISPの名前)

var sessionUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type sessionFetcher interface {
	Fetch(sessionUUID, ipVersion string) (schema.SessionInfo, error)
}

// nilなら，元のLibreSpeedの画像を出す
var sessionDB sessionFetcher

func initSessions(conf *config.Config) {
	if conf.SessionsTable == "" {
		return
	}
	if conf.DatabaseType != "mysql" {
		log.Fatal("sessions_table requires database_type=\"mysql\"")
	}
	db, err := mysql.OpenSessions(conf.DatabaseHostname, conf.DatabaseUsername, conf.DatabasePassword, conf.DatabaseName, conf.SessionsTable)
	if err != nil {
		log.Fatalf("Cannot open sessions table: %s", err)
	}
	sessionDB = db
}

// parseSession は，計測結果と一緒に送られたセッションのuuidとIPバージョンを取り出す
func parseSession(telemetryExtra string) (sessionUUID, ipVersion string, ok bool) {
	var extra struct {
		Extra struct {
			TypeName    string `json:"type_name"`
			SessionUUID string `json:"speedtest_session_uuid"`
		} `json:"extra"`
	}
	// 古いクライアントの結果には入っていない
	if err := json.Unmarshal([]byte(telemetryExtra), &extra); err != nil || !sessionUUIDPattern.MatchString(extra.Extra.SessionUUID) {
		return "", "", false
	}
	return extra.Extra.SessionUUID, extra.Extra.TypeName, true
}

// fetchSession は，分からない項目を空にして返す
func fetchSession(telemetryExtra string) schema.SessionInfo {
	uuid, ipVersion, ok := parseSession(telemetryExtra)
	if !ok {
		return schema.SessionInfo{}
	}
	info, err := sessionDB.Fetch(uuid, ipVersion)
	if err != nil {
		log.Errorf("Error fetching session: %s", err)
	}
	return info
}

// fetchOtherResult は，同じセッションで計測した，もう一方のIPバージョンの結果を返す．無ければnil
func fetchOtherResult(record *schema.TelemetryData, session schema.SessionInfo) *schema.TelemetryData {
	uuid, ipVersion, ok := parseSession(record.Extra)
	if !ok || session.IPv4ID == "" || session.IPv6ID == "" {
		return nil
	}
	own, otherID, otherVersion := session.IPv4ID, session.IPv6ID, "ipv6"
	if ipVersion == "ipv6" {
		own, otherID, otherVersion = session.IPv6ID, session.IPv4ID, "ipv4"
	}
	if own != record.UUID {
		return nil
	}
	other, err := database.DB.FetchByUUID(otherID)
	if err != nil {
		log.Errorf("Error fetching the other result of the session: %s", err)
		return nil
	}
	// 同じセッションの結果であることを確かめる
	if u, v, ok := parseSession(other.Extra); !ok || u != uuid || v != otherVersion {
		return nil
	}
	return other
}

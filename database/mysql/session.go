package mysql

import (
	"database/sql"
	"fmt"

	"github.com/librespeed/speedtest/database/schema"
)

// Sessions は，v3backendのセッションのテーブルから，パケロス率，hop数，ISPの名前，両方のIPバージョンの結果のIDを読む
type Sessions struct {
	db    *sql.DB
	table string
}

func OpenSessions(hostname, username, password, database, table string) (*Sessions, error) {
	conn, err := openForTable(hostname, username, password, database, table)
	if err != nil {
		return nil, err
	}
	return &Sessions{db: conn, table: table}, nil
}

// Fetch のipVersionは "ipv4" か "ipv6"．パケロス率とhop数は，計算が終わっていなければnil
func (p *Sessions) Fetch(sessionUUID, ipVersion string) (schema.SessionInfo, error) {
	var info schema.SessionInfo
	if ipVersion != "ipv4" && ipVersion != "ipv6" {
		return info, fmt.Errorf("invalid IP version: %q", ipVersion)
	}
	stmt := "SELECT IF(metrics_calculated_at IS NULL, NULL, retransmit_rate_dl_" + ipVersion + ")," +
		" IF(metrics_calculated_at IS NULL, NULL, retransmit_rate_ul_" + ipVersion + ")," +
		" IF(metrics_calculated_at IS NULL, NULL, hop_count_" + ipVersion + ")," +
		" COALESCE(info_" + ipVersion + "_org, '')," +
		" COALESCE(speed_ipv4_id, ''), COALESCE(speed_ipv6_id, '')" +
		" FROM " + p.table + " WHERE uuid = ?"
	err := p.db.QueryRow(stmt, sessionUUID).Scan(&info.DownloadLoss, &info.UploadLoss, &info.Hops, &info.ISP, &info.IPv4ID, &info.IPv6ID)
	if err == sql.ErrNoRows {
		return schema.SessionInfo{}, nil
	}
	return info, err
}

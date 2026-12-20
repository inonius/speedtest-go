package mysql

import (
	"database/sql"
	"fmt"

	"github.com/librespeed/speedtest/database/schema"
)

// PacketLoss は，v3backendが計算したパケロス率をセッションのテーブルから読む
type PacketLoss struct {
	db    *sql.DB
	table string
}

func OpenPacketLoss(hostname, username, password, database, table string) (*PacketLoss, error) {
	conn, err := openForTable(hostname, username, password, database, table)
	if err != nil {
		return nil, err
	}
	return &PacketLoss{db: conn, table: table}, nil
}

// Fetch のipVersionは "ipv4" か "ipv6"．まだ計算されていなければ値はnil
func (p *PacketLoss) Fetch(sessionUUID, ipVersion string) (schema.PacketLoss, error) {
	var loss schema.PacketLoss
	if ipVersion != "ipv4" && ipVersion != "ipv6" {
		return loss, fmt.Errorf("invalid IP version: %q", ipVersion)
	}
	stmt := "SELECT retransmit_rate_dl_" + ipVersion + ", retransmit_rate_ul_" + ipVersion +
		" FROM " + p.table + " WHERE uuid = ? AND metrics_calculated_at IS NOT NULL"
	err := p.db.QueryRow(stmt, sessionUUID).Scan(&loss.Download, &loss.Upload)
	if err == sql.ErrNoRows {
		return schema.PacketLoss{}, nil
	}
	return loss, err
}

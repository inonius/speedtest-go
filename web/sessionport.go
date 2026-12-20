package web

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"time"

	log "github.com/sirupsen/logrus"

	"github.com/librespeed/speedtest/config"
	"github.com/librespeed/speedtest/database/mysql"
	"github.com/librespeed/speedtest/database/schema"
)

// inonius: パケロス率の計測のため，計測に使われた接続 (接続元のIPとポート) とセッションの対応を記録する．
// 観測サーバ(Tstat)が記録したTCPフローと，IP・ポート・時刻で突き合わせる．

const sessionPortQueueSize = 4096

// Tstatは接続が閉じてから記録する．ブラウザは使い終えた接続を数分開いたままにするため，サーバから閉じる
const recordedConnIdleTimeout = 3 * time.Second

type connAddrKey struct{}

var (
	sessionUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

	// nilなら記録しない
	sessionPortQueue chan schema.SessionPort
)

func startSessionPortRecorder(conf *config.Config) {
	if conf.SessionPortsTable == "" {
		return
	}
	if conf.DatabaseType != "mysql" {
		log.Fatal("session_ports_table requires database_type=\"mysql\"")
	}
	rec, err := mysql.OpenSessionPorts(conf.DatabaseHostname, conf.DatabaseUsername, conf.DatabasePassword, conf.DatabaseName, conf.SessionPortsTable)
	if err != nil {
		log.Fatalf("Cannot start session port recorder: %s", err)
	}
	sessionPortQueue = make(chan schema.SessionPort, sessionPortQueueSize)
	go func() {
		for p := range sessionPortQueue {
			if err := rec.Insert(p); err != nil {
				log.Errorf("Error recording session port: %s", err)
			}
		}
	}()
	log.Infof("Recording session ports to %s", conf.SessionPortsTable)
}

// closeIdleConns は，使われなくなった接続をサーバから閉じるようにする．
// 通常の閉じ方(FIN)では，ブラウザが応じるまでTstatに接続の終わりが伝わらないため，RSTで閉じる．
func closeIdleConns(srv *http.Server) {
	srv.IdleTimeout = recordedConnIdleTimeout
	srv.ConnState = func(c net.Conn, state http.ConnState) {
		if t, ok := c.(interface{ NetConn() net.Conn }); ok { // TLS
			c = t.NetConn()
		}
		tcp, ok := c.(*net.TCPConn)
		if !ok {
			return
		}
		switch state {
		case http.StateIdle:
			_ = tcp.SetLinger(0)
		case http.StateActive:
			_ = tcp.SetLinger(-1) // 通信中は通常の閉じ方に戻す
		}
	}
}

// keepConnAddr はRealIPなどがRemoteAddrを書き換える前に，実際の接続元を控えておく
func keepConnAddr(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), connAddrKey{}, r.RemoteAddr)))
	})
}

// recordSessionPort は計測を遅らせないよう，キューに入れるだけで戻る
func recordSessionPort(r *http.Request, endpoint string) {
	if sessionPortQueue == nil {
		return
	}
	uuid := r.URL.Query().Get("uuid")
	if !sessionUUIDPattern.MatchString(uuid) {
		return
	}
	connAddr, _ := r.Context().Value(connAddrKey{}).(string)
	addr, err := net.ResolveTCPAddr("tcp", connAddr)
	if err != nil {
		return
	}
	// IPv4は4バイトに揃える (Tstat側の記録と一致させる)
	ip := addr.IP.To16()
	if v4 := addr.IP.To4(); v4 != nil {
		ip = v4
	}
	p := schema.SessionPort{
		RecordedAt:  time.Now(),
		SessionUUID: uuid,
		ClientIP:    ip,
		ClientPort:  addr.Port,
		Endpoint:    endpoint,
	}
	select {
	case sessionPortQueue <- p:
	default:
		log.Warn("Session port queue is full, dropping a record")
	}
}

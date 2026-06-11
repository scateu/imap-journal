package main

import (
	"crypto/tls"
	"log"
	"net"
	"sync"
	"time"
)

const (
	maxConnections    = 100
	connTimeout       = 5 * time.Minute
	maxLineLength     = 64 * 1024       // 64KB per line
	maxAppendSize     = 10 * 1024 * 1024 // 10MB max append
	rateLimitPerIP    = 10               // max connections per IP
	rateLimitWindow   = time.Minute
)

type Server struct {
	journal    *Journal
	mu         sync.Mutex
	connCount  int
	ipCount    map[string]*ipTracker
	ipMu       sync.Mutex
}

type ipTracker struct {
	count    int
	firstSeen time.Time
}

func NewServer(journal *Journal) *Server {
	return &Server{
		journal: journal,
		ipCount: make(map[string]*ipTracker),
	}
}

func (s *Server) ListenAndServe(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	return s.serve(ln)
}

func (s *Server) ListenAndServeTLS(addr, certFile, keyFile string) error {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	ln, err := tls.Listen("tcp", addr, tlsConfig)
	if err != nil {
		return err
	}
	defer ln.Close()
	return s.serve(ln)
}

func (s *Server) serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("Accept error: %v", err)
			continue
		}

		// Check total connection limit
		s.mu.Lock()
		if s.connCount >= maxConnections {
			s.mu.Unlock()
			log.Printf("Connection limit reached, rejecting %s", conn.RemoteAddr())
			conn.Close()
			continue
		}
		s.connCount++
		s.mu.Unlock()

		// Check per-IP rate limit
		ip := extractIP(conn.RemoteAddr())
		if !s.checkIPRate(ip) {
			log.Printf("Rate limit exceeded for IP %s", ip)
			s.mu.Lock()
			s.connCount--
			s.mu.Unlock()
			conn.Close()
			continue
		}

		go func() {
			defer func() {
				s.mu.Lock()
				s.connCount--
				s.mu.Unlock()
			}()
			sess := NewSession(conn, s.journal)
			sess.Serve()
		}()
	}
}

func (s *Server) checkIPRate(ip string) bool {
	s.ipMu.Lock()
	defer s.ipMu.Unlock()

	now := time.Now()
	tracker, ok := s.ipCount[ip]
	if !ok {
		s.ipCount[ip] = &ipTracker{count: 1, firstSeen: now}
		return true
	}

	if now.Sub(tracker.firstSeen) > rateLimitWindow {
		tracker.count = 1
		tracker.firstSeen = now
		return true
	}

	tracker.count++
	return tracker.count <= rateLimitPerIP
}

func extractIP(addr net.Addr) string {
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.IP.String()
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

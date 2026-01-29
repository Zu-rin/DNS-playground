package main

import (
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Zone represents a DNS zone with its records
type Zone struct {
	Name    string
	Serial  uint32
	Records []dns.RR
}

// DNSServer holds the server state
type DNSServer struct {
	zones       map[string]*Zone
	mu          sync.RWMutex
	secondaryIP string
}

// NewDNSServer creates a new DNS server instance
func NewDNSServer(secondaryIP string) *DNSServer {
	s := &DNSServer{
		zones:       make(map[string]*Zone),
		secondaryIP: secondaryIP,
	}
	s.initializeZones()
	return s
}

// initializeZones sets up the initial zones including catalog zone
func (s *DNSServer) initializeZones() {
	// Catalog Zone (RFC 9432)
	catalogZone := &Zone{
		Name:   "catalog.internal.",
		Serial: 2024010101,
		Records: []dns.RR{
			s.newSOA("catalog.internal.", 2024010101),
			s.newNS("catalog.internal.", "ns1.catalog.internal."),
			s.newA("ns1.catalog.internal.", "10.0.2.10"),
			// Catalog zone version
			s.newTXT("version.catalog.internal.", "2"),
			// Member zone entry for example.com
			// Format: <unique-id>.zones.catalog.internal. PTR example.com.
			s.newPTR("example-com.zones.catalog.internal.", "example.com."),
			// Member zone entry for team-jj.com
			s.newPTR("team-jj-com.zones.catalog.internal.", "team-jj.com."),
		},
	}
	s.zones["catalog.internal."] = catalogZone

	// example.com zone
	exampleZone := &Zone{
		Name:   "example.com.",
		Serial: 2024010101,
		Records: []dns.RR{
			s.newSOA("example.com.", 2024010101),
			s.newNS("example.com.", "ns1.example.com."),
			s.newA("ns1.example.com.", "10.0.2.10"),
			s.newA("www.example.com.", "192.168.1.100"),
			s.newA("mail.example.com.", "192.168.1.101"),
			s.newMX("example.com.", 10, "mail.example.com."),
			s.newTXT("example.com.", "v=spf1 mx -all"),
		},
	}
	s.zones["example.com."] = exampleZone

	// team-jj.com zone
	teamJJZone := &Zone{
		Name:   "team-jj.com.",
		Serial: 2024010101,
		Records: []dns.RR{
			s.newSOA("team-jj.com.", 2024010101),
			s.newNS("team-jj.com.", "ns1.team-jj.com."),
			s.newA("ns1.team-jj.com.", "10.0.2.10"),
			s.newA("www.team-jj.com.", "10.0.0.1"),
			s.newAAAA("ipv6.team-jj.com.", "2001:db8::1"),
		},
	}
	s.zones["team-jj.com."] = teamJJZone
}

// Helper functions to create DNS records
func (s *DNSServer) newSOA(zone string, serial uint32) *dns.SOA {
	return &dns.SOA{
		Hdr:     dns.RR_Header{Name: zone, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 3600},
		Ns:      "ns1." + zone,
		Mbox:    "hostmaster." + zone,
		Serial:  serial,
		Refresh: 3600,
		Retry:   600,
		Expire:  86400,
		Minttl:  300,
	}
}

func (s *DNSServer) newNS(zone, ns string) *dns.NS {
	return &dns.NS{
		Hdr: dns.RR_Header{Name: zone, Rrtype: dns.TypeNS, Class: dns.ClassINET, Ttl: 3600},
		Ns:  ns,
	}
}

func (s *DNSServer) newA(name, ip string) *dns.A {
	return &dns.A{
		Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
		A:   net.ParseIP(ip),
	}
}

func (s *DNSServer) newAAAA(name, ip string) *dns.AAAA {
	return &dns.AAAA{
		Hdr:  dns.RR_Header{Name: name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
		AAAA: net.ParseIP(ip),
	}
}

func (s *DNSServer) newMX(zone string, pref uint16, mx string) *dns.MX {
	return &dns.MX{
		Hdr:        dns.RR_Header{Name: zone, Rrtype: dns.TypeMX, Class: dns.ClassINET, Ttl: 3600},
		Preference: pref,
		Mx:         mx,
	}
}

func (s *DNSServer) newTXT(name, txt string) *dns.TXT {
	return &dns.TXT{
		Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 300},
		Txt: []string{txt},
	}
}

func (s *DNSServer) newPTR(name, ptr string) *dns.PTR {
	return &dns.PTR{
		Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypePTR, Class: dns.ClassINET, Ttl: 3600},
		Ptr: ptr,
	}
}

// handleQuery handles regular DNS queries
func (s *DNSServer) handleQuery(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	m.Authoritative = true

	for _, q := range r.Question {
		log.Printf("Query: %s %s", q.Name, dns.TypeToString[q.Qtype])

		s.mu.RLock()
		// Find the zone for this query
		zoneName := s.findZone(q.Name)
		zone, exists := s.zones[zoneName]
		s.mu.RUnlock()

		if !exists {
			m.Rcode = dns.RcodeNameError
			continue
		}

		// Find matching records
		for _, rr := range zone.Records {
			if strings.EqualFold(rr.Header().Name, q.Name) && (q.Qtype == dns.TypeANY || rr.Header().Rrtype == q.Qtype) {
				m.Answer = append(m.Answer, rr)
			}
		}

		// If asking for SOA and no specific match, return zone SOA
		if q.Qtype == dns.TypeSOA && len(m.Answer) == 0 {
			for _, rr := range zone.Records {
				if rr.Header().Rrtype == dns.TypeSOA {
					m.Answer = append(m.Answer, rr)
					break
				}
			}
		}
	}

	w.WriteMsg(m)
}

// findZone finds the zone name for a given query name
func (s *DNSServer) findZone(name string) string {
	name = strings.ToLower(name)
	for zoneName := range s.zones {
		if strings.HasSuffix(name, zoneName) || name == zoneName {
			return zoneName
		}
	}
	// Check for exact catalog zone subdomains
	if strings.HasSuffix(name, "catalog.internal.") {
		return "catalog.internal."
	}
	return ""
}

// handleAXFR handles zone transfer requests
func (s *DNSServer) handleAXFR(w dns.ResponseWriter, r *dns.Msg) {
	if len(r.Question) == 0 {
		return
	}

	zoneName := strings.ToLower(r.Question[0].Name)
	log.Printf("AXFR request for zone: %s", zoneName)

	s.mu.RLock()
	zone, exists := s.zones[zoneName]
	s.mu.RUnlock()

	if !exists {
		log.Printf("AXFR: Zone %s not found", zoneName)
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeNameError)
		w.WriteMsg(m)
		return
	}

	// Find SOA record
	var soa *dns.SOA
	for _, rr := range zone.Records {
		if rr.Header().Rrtype == dns.TypeSOA {
			soa = rr.(*dns.SOA)
			break
		}
	}

	if soa == nil {
		log.Printf("AXFR: No SOA for zone %s", zoneName)
		return
	}

	// Create AXFR response
	ch := make(chan *dns.Envelope)
	tr := new(dns.Transfer)

	go func() {
		// Start with SOA
		env := &dns.Envelope{RR: []dns.RR{soa}}
		ch <- env

		// Send all records
		var records []dns.RR
		for _, rr := range zone.Records {
			if rr.Header().Rrtype != dns.TypeSOA {
				records = append(records, rr)
			}
		}
		if len(records) > 0 {
			ch <- &dns.Envelope{RR: records}
		}

		// End with SOA
		ch <- &dns.Envelope{RR: []dns.RR{soa}}
		close(ch)
	}()

	err := tr.Out(w, r, ch)
	if err != nil {
		log.Printf("AXFR transfer error: %v", err)
	}
	log.Printf("AXFR completed for zone: %s", zoneName)
}

// handleDNS routes queries to appropriate handlers
func (s *DNSServer) handleDNS(w dns.ResponseWriter, r *dns.Msg) {
	if len(r.Question) > 0 && r.Question[0].Qtype == dns.TypeAXFR {
		s.handleAXFR(w, r)
		return
	}
	s.handleQuery(w, r)
}

// sendNotify sends NOTIFY to secondary server for all zones
func (s *DNSServer) sendNotify() {
	s.mu.RLock()
	zones := make([]string, 0, len(s.zones))
	for name := range s.zones {
		zones = append(zones, name)
	}
	s.mu.RUnlock()

	for _, zoneName := range zones {
		s.sendNotifyForZone(zoneName)
	}
}

// sendNotifyForZone sends NOTIFY for a specific zone
func (s *DNSServer) sendNotifyForZone(zoneName string) {
	m := new(dns.Msg)
	m.SetNotify(zoneName)

	c := new(dns.Client)
	c.Net = "udp"

	addr := s.secondaryIP + ":53"
	reply, _, err := c.Exchange(m, addr)
	if err != nil {
		log.Printf("NOTIFY to %s for %s failed: %v", addr, zoneName, err)
		return
	}
	log.Printf("NOTIFY sent to %s for %s, response: %s", addr, zoneName, dns.RcodeToString[reply.Rcode])
}

// startNotifyLoop periodically sends NOTIFY to keep secondary updated
func (s *DNSServer) startNotifyLoop() {
	// Wait for secondary to be ready
	time.Sleep(10 * time.Second)

	// Send initial NOTIFY
	s.sendNotify()

	// Periodic NOTIFY (for demo purposes)
	ticker := time.NewTicker(60 * time.Second)
	for range ticker.C {
		log.Println("Sending periodic NOTIFY...")
		s.sendNotify()
	}
}

func main() {
	log.Println("Starting Go DNS Master Server...")

	// Secondary server IP
	secondaryIP := "10.0.2.11"

	server := NewDNSServer(secondaryIP)

	// Set up DNS handler
	dns.HandleFunc(".", server.handleDNS)

	// Start UDP server
	go func() {
		udpServer := &dns.Server{Addr: ":53", Net: "udp"}
		log.Println("Starting UDP server on :53")
		if err := udpServer.ListenAndServe(); err != nil {
			log.Fatalf("Failed to start UDP server: %v", err)
		}
	}()

	// Start TCP server (required for AXFR)
	go func() {
		tcpServer := &dns.Server{Addr: ":53", Net: "tcp"}
		log.Println("Starting TCP server on :53")
		if err := tcpServer.ListenAndServe(); err != nil {
			log.Fatalf("Failed to start TCP server: %v", err)
		}
	}()

	// Start NOTIFY loop in background
	go server.startNotifyLoop()

	log.Println("DNS Master Server is running...")
	log.Printf("Zones: catalog.internal., example.com., team-jj.com.")
	log.Printf("Secondary IP: %s", secondaryIP)

	// Keep running
	select {}
}

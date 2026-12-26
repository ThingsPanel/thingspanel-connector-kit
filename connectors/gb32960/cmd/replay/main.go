// replay is an offline test terminal; it never contacts a default external host.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/gb32960/internal/gb2016"
)

func main() {
	addr := flag.String("address", "127.0.0.1:32960", "local test receiver")
	file := flag.String("file", "testdata/terminal-session.hex", "one hex frame per line")
	now := flag.Bool("now", false, "explicitly replace fixture timestamps with current GMT+8 time")
	flag.Parse()
	b, e := os.ReadFile(*file)
	if e != nil {
		log.Fatal(e)
	}
	c, e := net.DialTimeout("tcp", *addr, 3*time.Second)
	if e != nil {
		log.Fatal(e)
	}
	defer c.Close()
	scan := bufio.NewScanner(strings.NewReader(string(b)))
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		raw, e := hex.DecodeString(line)
		if e != nil {
			log.Fatal(e)
		}
		f, e := gb2016.Parse(raw)
		if e != nil {
			log.Fatal(e)
		}
		if *now && len(f.Data) >= 6 {
			data := append([]byte(nil), f.Data...)
			copy(data, gb2016.TimeBytes(time.Now()))
			raw, e = gb2016.Encode(f.Command, 0xfe, f.VIN, data)
			if e != nil {
				log.Fatal(e)
			}
		}
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, e = c.Write(raw); e != nil {
			log.Fatal(e)
		}
		if f.Command == 1 || f.Command == 4 || f.Command == 7 || f.Command == 8 {
			h := make([]byte, 24)
			if _, e = io.ReadFull(c, h); e != nil {
				log.Fatal(e)
			}
			n := int(h[22])<<8 | int(h[23])
			tail := make([]byte, n+1)
			if _, e = io.ReadFull(c, tail); e != nil {
				log.Fatal(e)
			}
			expected, e := f.Ack(time.Now())
			if e != nil || h[0] != 0x23 || h[1] != 0x23 || h[3] != 1 || h[2] != f.Command || h[21] != 1 || !bytes.Equal(h[4:21], []byte(f.VIN)) || len(expected) != 25+n {
				log.Fatal("bad ACK")
			}
			ack := append(h, tail...)
			var check byte
			for _, v := range ack[2 : len(ack)-1] {
				check ^= v
			}
			if check != ack[len(ack)-1] {
				log.Fatal("bad ACK BCC")
			}
			if _, e := gb2016.ParseTime(tail[:n]); e != nil {
				log.Fatal(e)
			}
			if !bytes.Equal(tail[6:n], expected[30:len(expected)-1]) {
				log.Fatal("ACK payload changed")
			}
			fmt.Printf("ACK %02x success\n", f.Command)
		} else {
			fmt.Printf("sent report VIN=%s\n", f.VIN)
		}
	}
	if e = scan.Err(); e != nil {
		log.Fatal(e)
	}
}

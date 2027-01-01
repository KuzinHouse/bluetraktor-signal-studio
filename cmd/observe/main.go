package main

import (
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"os"
	"strings"
	"time"
)

func main() {
	seen := map[string][]string{}
	n := map[string]int{}
	c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://blue-traktor.com:1883").SetClientID(fmt.Sprint("sgR", time.Now().UnixMilli())).SetAutoReconnect(false))
	t := c.Connect()
	t.Wait()
	if t.Error() != nil {
		panic(t.Error())
	}
	t = c.SubscribeMultiple(map[string]byte{"USEPI/#": 0, "TRAKTOR/#": 0}, func(_ mqtt.Client, m mqtt.Message) {
		k := m.Topic()
		if _, ok := seen[k]; ok {
			return
		}
		p := strings.Split(k, "/")[0]
		n[p]++
		if n[p] < 3 {
			fmt.Println(k, string(m.Payload()[:min(300, len(m.Payload()))]))
		}
		seen[k] = []string{}
		var rows []map[string]any
		if json.Unmarshal(m.Payload(), &rows) == nil {
			for _, r := range rows {
				if id, ok := r["@id"].(string); ok {
					if strings.HasSuffix(id, "_unit") {
						id += fmt.Sprint("=", r["value"])
					}
					seen[k] = append(seen[k], id)
				}
			}
		}
	})
	t.Wait()
	fmt.Println(t.Error())
	time.Sleep(12 * time.Second)
	c.Disconnect(500)
	fmt.Println(n)
	b, _ := json.Marshal(seen)
	os.WriteFile("observed.json", b, 0600)
}

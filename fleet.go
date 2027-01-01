package main

import (
	"encoding/json"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"log"
	"math"
	"time"
)

const fleetRoot = "USEPI/FLEET-30/04285/REFINERY-ORG/REFINERY-01/PRIMARY-PROCESSING/AVT-10/FEED/P-101A/"

var fleetStart = time.Date(2027, 1, 1, 18, 53, 17, 0, time.UTC)

func fleetFrame(at time.Time) (string, map[string][]byte) {
	t := math.Max(0, at.Sub(fleetStart).Seconds())
	i := int(t/20) % 4
	m := [4]float64{1, 1.14, .79, .94}[i]
	s := math.Sin(t * .54)
	frame := make(map[string][]byte, 7)
	add := func(group, k, unit string, v any) {
		if n, ok := v.(float64); ok {
			p := 1e4
			if k == "runHours" {
				p = 1e6
			}
			v = math.Round(n*p) / p
		}
		nodes := []Node{{k, "value", v}, {"timestamp", "value", at.UTC().Format("2006-01-02T15:04:05.000Z")}}
		if unit != "" {
			nodes = append(nodes, Node{k + "_unit", "value", unit})
		}
		nodes = append(nodes, Node{"quality", "value", 100})
		b, err := json.Marshal(nodes)
		if err != nil {
			panic(err)
		}
		frame[fleetRoot+group+"/"+k] = b
	}
	add("measurement", "suctionPressure", "kPa", 120-35*(m-1)+4*s)
	add("measurement", "dischargePressure", "kPa", 840*m+15*s)
	add("measurement", "flow", "t/h", 170*m+5*s)
	add("diagnostic", "bearingTemperature", "°C", 57+18*(m-1)+1.4*math.Sin(t*.23))
	add("diagnostic", "vibration", "mm/s", 2.1*m+.12*s)
	add("diagnostic", "runHours", "h", 3725.10222+t/3600)
	add("state", "runState", "", "RUNNING")
	return [4]string{"normal", "high", "reduced", "recovery"}[i], frame
}

// One fixed destination. Public HTTP requests cannot change the publisher.
func publishFleet() {
	opts := mqtt.NewClientOptions().AddBroker("tcp://demo.blue-traktor.com:1883").SetClientID("studio-fleet04285-tw").SetAutoReconnect(false).SetConnectTimeout(8 * time.Second).SetWriteTimeout(5 * time.Second)
	for {
		c := mqtt.NewClient(opts)
		token := c.Connect()
		token.Wait()
		if token.Error() != nil {
			log.Printf("Fleet 04285 connect: %v", token.Error())
		} else {
			ticker := time.NewTicker(time.Second)
			previous := ""
			for range ticker.C {
				mode, frame := fleetFrame(time.Now())
				pending := make([]mqtt.Token, 0, 7)
				for topic, b := range frame {
					pending = append(pending, c.Publish(topic, 1, false, b))
				}
				ok := true
				for _, p := range pending {
					if !p.WaitTimeout(6*time.Second) || p.Error() != nil {
						ok = false
						break
					}
				}
				if !ok {
					log.Print("Fleet 04285: missing MQTT acknowledgement")
					break
				}
				if previous != mode {
					log.Printf("Fleet 04285 %s MQTT ACK 7/7", mode)
					previous = mode
				}
			}
			ticker.Stop()
			c.Disconnect(100)
		}
		time.Sleep(10 * time.Second)
	}
}

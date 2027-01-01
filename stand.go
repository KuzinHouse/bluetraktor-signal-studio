package main

import (
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"time"
)

// Check the two explicitly selected synthetic inputs before publishing.
func (r *Run) checkStand(broker string, list []Signal) error {
	opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("check%x", time.Now().UnixNano())).SetConnectTimeout(10 * time.Second).SetAutoReconnect(false)
	c := mqtt.NewClient(opts)
	check := func(t mqtt.Token) error {
		select {
		case <-t.Done():
			return t.Error()
		case <-time.After(14 * time.Second):
			return fmt.Errorf("Таймаут проверки HTS")
		case <-r.ctx.Done():
			return r.ctx.Err()
		}
	}
	if err := check(c.Connect()); err != nil {
		return err
	}
	defer c.Disconnect(150)
	seen := make(chan bool, 1)
	targets := map[string]byte{}
	for _, s := range list {
		targets["USEPI/"+s.Path] = 0
	}
	sub := c.SubscribeMultiple(targets, func(_ mqtt.Client, _ mqtt.Message) {
		select {
		case seen <- true:
		default:
		}
	})
	if err := check(sub); err != nil {
		return err
	}
	result, ok := sub.(*mqtt.SubscribeToken)
	if !ok || len(result.Result()) != len(targets) {
		return fmt.Errorf("Нет подтверждения подписки HTS")
	}
	for _, v := range result.Result() {
		if v > 2 {
			return fmt.Errorf("Подписка HTS отклонена")
		}
	}
	select {
	case <-seen:
		return fmt.Errorf("В канале HTS уже есть данные. Запуск отменён")
	case <-time.After(8 * time.Second):
		if !c.IsConnectionOpen() {
			return fmt.Errorf("Проверка HTS прервана")
		}
		return nil
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
}

package telegram

import (
	"encoding/json"
	"log/slog"
	"os"

	tBot "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
)

var (
	Bot *tBot.BotAPI
)

const telegram_API_key = "7776092712:AAHSm_uQ8cfOsoMhCAa7g2GSzCu_xZAgwh4"

var Receivers = map[string][]int64{}

type ReceiverConfig struct {
	Category    string `json:"category"`
	SnifferName string `json:"sniffer_name"`
	Chat        int64  `json:"chat_id"`
	Batched     int    `json:"batched"`
}

func compileReceivers() error {
	var receiverList = make([]ReceiverConfig, 18, 18)
	bytes, err := os.ReadFile("receivers.json")
	if err != nil {
		return err
	}

	err = json.Unmarshal(bytes, &receiverList)
	if err != nil {
		return err
	}

	for _, r := range receiverList {
		if Receivers[r.SnifferName] == nil {
			Receivers[r.SnifferName] = []int64{0, 0, 0}
		}
		Receivers[r.SnifferName][r.Batched] = r.Chat
	}

	return nil
}

func init() {
	if err := compileReceivers(); err != nil {
		panic("could not compile receivers")
	}

	bot, err := tBot.NewBotAPI(telegram_API_key)
	if err != nil {
		panic("could not make telegram bot API")
	}

	msgCfg := tBot.NewMessage(6429905986, "Restarted the sniffer")

	bot.Send(msgCfg)
	Bot = bot
}

func sendTaskMessage(t *gincana.TaskJSON) error {
	var sendBatchedID int64
	receiver := Receivers[t.Sector]

	sendAllID := receiver[2]
	if t.Batch == "0" {
		sendBatchedID = receiver[0]
	} else {
		sendBatchedID = receiver[1]
	}

	sendMsgCfg := tBot.NewMessage(sendAllID, t.BoardDescription)

	_, err := Bot.Send(sendMsgCfg)
	if err != nil {
		slog.Error("failed to send message to all group", "num", t.Number, "err", err.Error())
		return err
	}

	sendMsgCfg.ChatID = sendBatchedID

	_, err = Bot.Send(sendMsgCfg)
	if err != nil {
		slog.Error("failed to send message to batched group", "num", t.Number, "err", err.Error())
		return err
	}

	return nil
}

func Run() {
	for t := range watcher.NotifyChan {
		slog.Info("Telegram: received task", "num", t.Number)
		err := sendTaskMessage(t)
		if err != nil {
			slog.Error("Telegram: failed to send task", "num", t.Number, "err", err.Error())
			continue
		}
		watcher.UpdateLastRead("tasks/" + t.Number + "/task.json")
	}
}

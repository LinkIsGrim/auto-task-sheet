package telegram

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"time"

	tBot "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/vikunja"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
)

const debug_chat = 6429905986

var (
	bot        *tBot.BotAPI
	Enabled    = strings.EqualFold(os.Getenv("USE_TELEGRAM"), "true")
	dry_run    = strings.EqualFold(os.Getenv("DRY_RUN"), "true")
	api_key    string
	start_time time.Time
	receivers  = map[string][]int64{}
)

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
		if receivers[r.SnifferName] == nil {
			receivers[r.SnifferName] = []int64{0, 0, 0}
		}
		receivers[r.SnifferName][r.Batched] = r.Chat
	}

	return nil
}

func init() {
	if !Enabled {
		return
	}

	if err := compileReceivers(); err != nil {
		panic("Telegram: could not compile receivers")
	}

	api_key = os.Getenv("TELEGRAM_API_KEY")
	valid, err := isValidBotAPIKey(api_key)
	if err != nil {
		panic("Telegram: error parsing API key: " + err.Error())
	}

	if !valid {
		panic("Telegram: invalid API key, exiting")
	}

	bot, err = tBot.NewBotAPI(api_key)
	if err != nil {
		panic("Telegram: could not make API Bot: " + err.Error())
	}

	start_time = time.Now().UTC()
	msgCfg := tBot.NewMessage(debug_chat, "Restarted the sniffer at "+start_time.Format(time.RFC3339))

	bot.Send(msgCfg)
}

func sendToAllSectors(content string) {
	for k, v := range receivers {
		sendAllID := v[2]
		sendMsgCfg := tBot.NewMessage(sendAllID, content)

		slog.Debug("Telegram: sending message")
		retries := 0
		for _, err := bot.Send(sendMsgCfg); err != nil; {
			slog.Error("Telegram: failed to ,essage", "err", err.Error(), "retries", retries)
			retries++
			if retries > 3 {
				slog.Error("Telegram: giving up on sending message", "receiver", k, "chat", v)
				break
			}
		}
	}
}

func handleUpdates() {
	var lastUpdateID = 0
	for range time.Tick(1 * time.Second) {
		// Configure update parameters
		updateConfig := tBot.NewUpdate(lastUpdateID + 1)
		updateConfig.Timeout = 1 // Short timeout since we're polling manually

		updates, err := bot.GetUpdates(updateConfig)
		if err != nil {
			slog.Warn("Telegram: failed to get updates", "err", err.Error())
			continue
		}

		for _, update := range updates {
			if update.Message == nil { // Ignore non-Message updates
				continue
			}

			// Get the update's timestamp
			updateTime := time.Unix(int64(update.Message.Date), 0)

			// If the update is older than start_time, set lastUpdateID and skip
			if updateTime.Before(start_time) {
				if update.UpdateID > lastUpdateID {
					lastUpdateID = update.UpdateID
				}
				continue
			}

			// Update lastUpdateID for newer updates
			if update.UpdateID > lastUpdateID {
				lastUpdateID = update.UpdateID
			}

			// Handle commands for updates after start_time
			if update.Message.IsCommand() {
				msg := tBot.NewMessage(update.Message.Chat.ID, "")

				switch update.Message.Command() {
				case "ping":
					msg.Text = "Pong! Operating since: " + start_time.Format(time.RFC3339)
					if vikunja.Enabled {
						msg.Text += "\nVikunja is enabled, pointing to " + os.Getenv("VIKUNJA_HOST")
						err := vikunja.Ping()
						if err == nil {
							msg.Text += "\nPinging Vikunja succesful"
						} else {
							msg.Text += "\nPinging Vikunja failed"
						}
					}
				case "message":
					if update.Message.Chat.ID == debug_chat {
						slog.Info("Telegram: received /message command", "content", update.Message.CommandArguments())
						message := "AVISO: " + update.Message.CommandArguments()
						sendToAllSectors(message)
						msg.Text = "Sent message\n```\n" + message + "\n```\nto all receivers"
					} else {
						msg.Text = "Not an authorized user. How'd you find this?"
					}
				default:
					msg.Text = "I only respond to /ping right now!"
				}

				// Send the message
				retries := 0
				for _, err := bot.Send(msg); err != nil; {
					slog.Error("Telegram: failed to respond to command", "err", err.Error(), "retries", retries, "command", update.Message.Command())
					retries++
					if retries > 3 {
						slog.Error("Telegram: giving up on responding to command")
						break
					}
				}
			}
		}
	}
}

func sendTaskMessage(t *gincana.TaskJSON) error {
	var sendBatchedID int64
	receiver := receivers[t.Sector]

	sendAllID := receiver[2]
	if t.Batch == "0" {
		sendBatchedID = receiver[0]
	} else {
		sendBatchedID = receiver[1]
	}

	sendMsgCfg := tBot.NewMessage(sendAllID, t.BoardDescription)

	_, err := bot.Send(sendMsgCfg)
	if err != nil {
		slog.Error("failed to send message to all group", "num", t.Number, "err", err.Error())
		return err
	}

	sendMsgCfg.ChatID = sendBatchedID

	_, err = bot.Send(sendMsgCfg)
	if err != nil {
		slog.Error("failed to send message to batched group", "num", t.Number, "err", err.Error())
		return err
	}

	return nil
}

func Run() {
	if !Enabled {
		slog.Error("Telegram: Run called but service not enabled, exiting")
		slog.Error("Telegram: Set env USE_TELEGRAM=true to enable")
		return
	}

	go handleUpdates()

	for t := range watcher.RegisterNotificationService("telegram") {
		slog.Info("Telegram: received task", "num", t.Number)
		if !dry_run {
			err := sendTaskMessage(t)
			if err != nil {
				slog.Error("Telegram: failed to send task", "num", t.Number, "err", err.Error())
				continue
			}
		}
		watcher.UpdateLastRead("tasks/" + t.Number + "/task.json")
	}
}

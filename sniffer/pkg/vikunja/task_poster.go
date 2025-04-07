package vikunja

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
	"golang.org/x/net/html/charset"
)

const (
	vikunja_host         = "http://34.95.155.195:3456/api/v1"
	vikunja_content_type = "application/json"
)

var jwt_token = getJWTAuth("salluci", "12345678")

type task struct {
	Id          int           `json:"id"`
	Description string        `json:"description"`
	Title       string        `json:"title"`
	Labels      []interface{} `json:"labels"`
}

type responseLogin struct {
	Token string `json:"token"`
}

func init() {
	go refreshJWT()
}

func refreshJWT() {
	for range time.Tick(10 * time.Minute) {
		slog.Debug("refreshing vikunja auth")
		jwt_token = getJWTAuth("salluci", "12345678")
	}
}

func getJWTAuth(username, password string) string {
	var response responseLogin

	authReqBody := strings.NewReader(fmt.Sprintf(
		`{"username":"%s","password":"%s","longtoken":true}`, username, password),
	)
	req, _ := http.NewRequest("POST", vikunja_host+"/login", authReqBody)
	req.Header.Add("Content-Type", vikunja_content_type)

	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)

	json.Unmarshal(body, &response)

	return response.Token
}

var (
	BatchProjectIDMap = map[string]string{
		"0": "6", //ForaDeLote
		"1": "3", //Lote1
		"2": "4", //Lote2
		"3": "5", //Lote3
	}
	CategoryLabelMap = map[string]int{
		"Artística": 1,
		"Charadas":  2,
		"Diversas":  3,
		"Esportiva": 4,
		"Rua":       5,
		"Mídias":    6,
	}
)

func postTask(t *gincana.TaskJSON) (taskId int, err error) {
	// Prepare form data
	description := strings.ReplaceAll(t.BoardDescription, "\n", "<br>")
	description = strings.ReplaceAll(description, `"`, `\"`)
	description = strings.ReplaceAll(description, t.Link, "")
	description = strings.ReplaceAll(description, "Link: ",
		fmt.Sprintf("Link: <a target=\"_blank\" rel=\"noopener noreferrer nofollow\" href=\"%s\">%s</a>", t.Link, t.Link),
	)

	reqBody, _ := json.Marshal(task{
		Description: description,
		Title:       t.Number + " - " + t.Title,
	})

	req, _ := http.NewRequest(
		"PUT",
		vikunja_host+"/projects/"+BatchProjectIDMap[t.Batch]+"/tasks",
		bytes.NewReader(reqBody),
	)

	req.Header.Set("Content-Type", vikunja_content_type)
	req.Header.Set("Authorization", "Bearer "+jwt_token)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Error("error posting task", "num", t.Number, "err", err.Error())
		return -1, err
	}
	defer res.Body.Close()

	// Detect and convert encoding to UTF-8
	reader, err := charset.NewReader(res.Body, res.Header.Get("Content-Type"))
	if err != nil {
		slog.Error("failed to create charset reader", "err", err.Error())
		return -1, err
	}

	// Read the response
	body, err := io.ReadAll(reader)
	if err != nil {
		slog.Error("failed to read response", "err", err.Error())
		return -1, err
	}

	var postedTask task
	_ = json.Unmarshal(body, &postedTask)

	return postedTask.Id, nil
}

func setTaskLabels(t *gincana.TaskJSON, vTaskID int) {
	label := CategoryLabelMap[t.Sector]

	putLabelReqBody := fmt.Sprintf(`{"label_id": %d}`, label)

	putEndpoint := vikunja_host + "/tasks/" + fmt.Sprintf("%d", vTaskID) + "/labels"

	req, _ := http.NewRequest(
		"PUT",
		putEndpoint,
		strings.NewReader(putLabelReqBody),
	)
	req.Header.Set("Content-Type", vikunja_content_type)
	req.Header.Set("Authorization", "Bearer "+jwt_token)

	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)

	slog.Debug("Poster: got response from label set", "res", string(body))
}

func Run() {
	for t := range watcher.PostChan {
		slog.Info("Poster: received task", "num", t.Number)
		posted_id, err := postTask(t)
		if err != nil {
			slog.Error("Posted: failed to post task", "num", t.Number, "err", err.Error())
			continue
		}
		setTaskLabels(t, posted_id)
		watcher.UpdateLastPosted("tasks/" + t.Number + "/task.json")
	}
}

package vikunja

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/util"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
	"golang.org/x/net/html/charset"
)

const (
	vikunja_content_type = "application/json"
)

var (
	Enabled = strings.EqualFold(os.Getenv("USE_VIKUNJA"), "true")
	dry_run = strings.EqualFold(os.Getenv("DRY_RUN"), "true")
)

var (
	jwt_token    string
	vikunja_host string
)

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
	if !Enabled {
		return
	}

	vikunja_user := os.Getenv("VIKUNJA_USER")
	if vikunja_user == "" {
		panic("Vikunja: bad input: username cannot be empty")
	}
	vikunja_pwd := os.Getenv("VIKUNJA_PWD")
	if vikunja_user == "" {
		panic("Vikunja: bad input: password cannot be empty")
	}
	vikunja_host = os.Getenv("VIKUNJA_HOST")
	if !util.IsValidURL(vikunja_host) {
		panic("Vikunja: bad input: host must be valid URL")
	}

	jwt_token = getJWTAuth(vikunja_user, vikunja_pwd)
	if !util.IsValidJWT(jwt_token) {
		panic("Vikunja: bad input: got bad JWT token from credentials")
	}

	go refreshJWT()
}

func refreshJWT() {
	for range time.Tick(5 * time.Second) {
		slog.Debug("Vikunja: refreshing auth")
		jwt_token = renewJWT(jwt_token)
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
	if res.StatusCode != 200 {
		slog.Error("failed to get JWT", "code", res.StatusCode, "response", body)
	}
	slog.Info("Vikunja: logged in successfully")

	return response.Token
}

func renewJWT(token string) string {
	var response responseLogin

	req, _ := http.NewRequest("POST", vikunja_host+"/user/token", bytes.NewReader([]byte{}))
	req.Header.Add("Content-Type", vikunja_content_type)
	req.Header.Add("Authorization", "Bearer "+token)

	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)

	json.Unmarshal(body, &response)
	if res.StatusCode != 200 {
		slog.Error("failed to renew JWT", "code", res.StatusCode, "response", body)
	}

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
		slog.Error("Vikunja: postTask: failed to create charset reader", "err", err.Error())
		return -1, err
	}

	// Read the response
	body, err := io.ReadAll(reader)
	if err != nil {
		slog.Error("Vikunja: postTask: failed to read response", "err", err.Error())
		return -1, err
	}
	if res.StatusCode != 201 {
		slog.Error("Vikunja: postTask: failed to post task", "err", body)
		return -1, fmt.Errorf(string(body))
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
	if res.StatusCode != 201 {
		slog.Error("Vikunja: postTask: failed to put label on task", "err", body)
	}
}

func Ping() error {
	getEndpoint := vikunja_host + "/info"
	req, _ := http.NewRequest(
		"GET",
		getEndpoint,
		bytes.NewReader([]byte{}),
	)

	res, err := http.DefaultClient.Do(req)
	if res.StatusCode != 200 || err != nil {
		slog.Error("failed to ping vikunja", "err", err.Error())
		return fmt.Errorf("failed to ping vikunja: %w", err)
	}
	slog.Info("Vikunja: received ping request", "code", res.StatusCode)

	return nil
}

func addAttachment(t *gincana.TaskJSON, vTaskID int) {
	bodyBytes, contentType, err := util.ReadToMultiPart("tasks/" + t.Number + "/" + t.LastUUID + ".png")
	if err != nil {
		slog.Info("Vikunja: addAttachment: failed to build multipart file", "err", err.Error())
	}

	putEndpoint := vikunja_host + "/tasks/" + fmt.Sprintf("%d", vTaskID) + "/attachments"

	req, _ := http.NewRequest(
		"PUT",
		putEndpoint,
		bytes.NewBuffer(bodyBytes),
	)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+jwt_token)

	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		slog.Error("Vikunja: addAttachment: failed to add attachment to task", "err", body)
	}
}

func Run() {
	if !Enabled {
		slog.Error("Vikunja: Run called but service not enabled, exiting")
		slog.Error("Vikunja: Set env USE_VIKUNJA=true to enable")
		return
	}

	for t := range watcher.RegisterPostService("vikunja") {
		slog.Info("Vikunja: received task", "num", t.Number)
		if !dry_run {
			posted_id, err := postTask(t)
			if err != nil {
				slog.Error("Posted: failed to post task", "num", t.Number, "err", err.Error())
				continue
			}
			setTaskLabels(t, posted_id)
			addAttachment(t, posted_id)
		}
		watcher.UpdateLastPosted("tasks/" + t.Number + "/task.json")
	}
}

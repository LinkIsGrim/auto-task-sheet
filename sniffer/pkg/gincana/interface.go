package gincana

type Task interface {
	Parse(data []byte) (Task, error)
	String() string
	SavePDF(filepath string) error
	GetData() []byte
	GetLink() string
	GetNumber() string
	GetFilePath() string
	WithCategory(string) Task
	Exists() bool
	ToJSON() (TaskJSON, error)
	GetBatch() string
}

type TaskList interface {
	Collect(mock bool) ([]byte, error)
	Parse(data []byte) ([]Task, error)
}

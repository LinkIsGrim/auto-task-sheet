package gincana

type Task interface {
	Parse(data []byte) error
	String()
	SavePDF(filepath, filename string) error
}

type TaskList interface {
	Collect(mock bool) ([]byte, error)
	Parse(data []byte) ([]*Task, error)
}

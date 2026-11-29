package terminal

import "fmt"

type Dimensions struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

func (d Dimensions) Validate() error {
	if d.Cols < 20 || d.Cols > 500 {
		return fmt.Errorf("terminal columns must be between 20 and 500")
	}
	if d.Rows < 5 || d.Rows > 300 {
		return fmt.Errorf("terminal rows must be between 5 and 300")
	}
	return nil
}

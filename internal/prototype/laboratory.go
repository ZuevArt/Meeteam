package prototype

import (
	"encoding/json"
	"meeteam/internal/lab"
	"meeteam/internal/model"
	"meeteam/internal/sources"
)

func (a *App) laboratoryRoutes() {
	a.route("POST /api/admin/lab", "admin", func(q *request) (any, error) {
		var in lab.Request
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		known := false
		for _, ad := range sources.All() {
			if ad.Source().ID == in.SourceID {
				known = true
				break
			}
		}
		if !known {
			return nil, bad("Выберите действующий источник")
		}
		report, e := lab.Run(q, in)
		if e != nil {
			return nil, bad(e.Error())
		}
		return report, nil
	})
	a.route("POST /api/admin/lab/validate", "admin", func(q *request) (any, error) {
		var in struct {
			Event json.RawMessage `json:"event"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		var event model.Event
		if e := json.Unmarshal(in.Event, &event); e != nil {
			return nil, bad("Ожидается объект события с корректными типами полей")
		}
		checks := []lab.Check{}
		err := validateEvent(event)
		checks = append(checks, lab.Check{Label: "Контракт нормализованного события", Passed: err == nil})
		message := ""
		if err != nil {
			message = err.Error()
		}
		event.IsTest = true
		return map[string]any{"passed": err == nil, "mode": "Проверка контракта нового адаптера", "explanation": "Карточка проверена без записи в БД. Для подключения нового источника добавьте адаптер и его фикстуры в реестр sources.All.", "checks": checks, "error": message, "event": event}, nil
	})
}

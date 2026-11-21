package prototype

import (
	"meeteam/internal/model"
	"testing"
)

func TestHackathonScope(t *testing.T) {
	for _, v := range []struct {
		event   model.Event
		allowed bool
	}{{model.Event{Title: "Олимпиада по ИИ"}, false}, {model.Event{Title: "Акселератор проектов"}, false}, {model.Event{Title: "Инженерные проекты", Description: "Всероссийский конкурс изобретений"}, false}, {model.Event{Title: "Лесной хакатон", Description: "Конкурс проектов"}, true}, {model.Event{Title: "LaunchPad Hacks", SourceID: "devpost"}, true}, {model.Event{Title: "Data challenge", SourceID: "kaggle"}, false}, {model.Event{Title: "Data challenge", Description: "Listed in a hackathon aggregator", SourceID: "kaggle"}, false}, {model.Event{Title: "Именные гранты ВТБ"}, false}} {
		if got := withinHackathonScope(v.event); got != v.allowed {
			t.Errorf("%s: %v", v.event.Title, got)
		}
	}
}

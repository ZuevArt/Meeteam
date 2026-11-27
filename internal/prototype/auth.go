package prototype

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

var Roles = []string{"Backend", "Frontend", "Fullstack", "Mobile", "ML / Data Science", "DevOps", "Дизайнер", "Аналитик", "Менеджер", "Тестировщик"}
var Skills = []string{"Rust", "Kotlin", "Swift", "PHP", "Ruby", "Dart", "Scala", "R", "HTML", "CSS", "Sass", "Tailwind CSS", "Angular", "Svelte", "Next.js", "Nuxt", "Redux", "React Native", "Flutter", "Android", "iOS", "Django", "FastAPI", "Flask", "Spring", ".NET", "Laravel", "NestJS", "Express", "REST API", "GraphQL", "gRPC", "WebSocket", "MySQL", "SQLite", "MongoDB", "Redis", "ClickHouse", "Elasticsearch", "Kafka", "RabbitMQ", "Linux", "Kubernetes", "Terraform", "Ansible", "CI/CD", "GitHub Actions", "GitLab CI", "AWS", "Yandex Cloud", "Nginx", "Prometheus", "Grafana", "PyTorch", "TensorFlow", "scikit-learn", "pandas", "NumPy", "NLP", "Computer Vision", "LLM", "RAG", "Data Engineering", "Apache Spark", "Airflow", "Jupyter", "Power BI", "Tableau", "A/B-тестирование", "Статистика", "Jest", "Vitest", "Playwright", "Cypress", "Selenium", "Postman", "Нагрузочное тестирование", "Информационная безопасность", "OAuth", "OWASP", "Прототипирование", "UX-исследования", "Дизайн-системы", "Adobe Illustrator", "Продуктовая аналитика", "Бизнес-анализ", "Системный анализ", "Scrum", "Kanban", "Product Management", "Презентации", "Копирайтинг", "Go", "Python", "JavaScript", "TypeScript", "Java", "C++", "C#", "React", "Vue", "Node.js", "SQL", "PostgreSQL", "Docker", "Git", "Figma", "UX/UI", "Machine Learning", "Аналитика", "Управление проектами", "Тестирование"}

type Profile struct {
	Name        string   `json:"name"`
	Skills      []string `json:"skills"`
	Role        string   `json:"role"`
	Experience  string   `json:"experience"`
	Description string   `json:"description"`
	Contact     string   `json:"contact"`
}

func (p Profile) valid() bool {
	if len(strings.TrimSpace(p.Name)) < 2 || len(p.Name) > 100 || len(p.Skills) == 0 || (p.Role != "" && !slices.Contains(Roles, p.Role)) || len(p.Experience) > 3000 || len(p.Description) > 3000 || len(p.Contact) > 250 {
		return false
	}
	seen := map[string]bool{}
	for _, s := range p.Skills {
		key := strings.ToLower(s)
		if !slices.Contains(Skills, s) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
func password(p string) error {
	if len([]rune(p)) < 10 || len(p) > 72 {
		return bad("Используйте не меньше 10 символов. Если пароль слишком длинный, сократите его")
	}
	return nil
}
func normalizedEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	addr, e := mail.ParseAddress(s)
	if e != nil || addr.Address != s || len(s) > 254 {
		return "", bad("Укажите корректный email")
	}
	return s, nil
}
func (a *App) limited(r *http.Request) bool {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := host
	now := time.Now()
	recent := []time.Time{}
	for _, v := range a.attempts[key] {
		if now.Sub(v) < 10*time.Minute {
			recent = append(recent, v)
		}
	}
	if len(a.attempts) > 5000 {
		for k, v := range a.attempts {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > 10*time.Minute {
				delete(a.attempts, k)
			}
		}
	}
	if len(recent) >= 20 {
		return true
	}
	a.attempts[key] = append(recent, now)
	return false
}
func (a *App) authRoutes() {
	a.route("GET /api/dictionaries", "public", func(q *request) (any, error) { return map[string]any{"roles": Roles, "skills": Skills}, nil })
	a.route("GET /api/auth/me", "public", func(q *request) (any, error) {
		if q.user.ID == "" {
			return map[string]any{"user": nil}, nil
		}
		return map[string]any{"user": q.user}, nil
	})
	a.route("POST /api/auth/register", "public", func(q *request) (any, error) {
		if a.limited(q.r) {
			return nil, &problem{429, "rate_limited", "Слишком много попыток. Повторите позже"}
		}
		var in struct {
			Email, Password, Name string
			Consent               bool
			Skills                []string `json:"skills"`
		}
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		email, e := normalizedEmail(in.Email)
		if e != nil {
			return nil, e
		}
		if e = password(in.Password); e != nil {
			return nil, e
		}
		if !in.Consent || len(strings.TrimSpace(in.Name)) < 2 || len(in.Name) > 100 {
			return nil, bad("Укажите имя и согласие с правилами")
		}
		profile := Profile{Name: strings.TrimSpace(in.Name), Skills: in.Skills}
		if !profile.valid() {
			return nil, bad("Выберите навыки из списка без повторов")
		}
		h, e := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
		if e != nil {
			return nil, e
		}
		id := uid()
		_, e = q.tx.Exec(q, `INSERT INTO users(id,email,password_hash,profile) VALUES($1,$2,$3,$4)`, id, email, string(h), jsonBytes(profile))
		if e != nil {
			return nil, e
		}
		return a.startSession(q, User{ID: id, Email: email, Role: "user"})
	})
	a.route("POST /api/auth/login", "public", func(q *request) (any, error) {
		if a.limited(q.r) {
			return nil, &problem{429, "rate_limited", "Слишком много попыток. Повторите позже"}
		}
		var in struct{ Email, Password string }
		if e := q.decode(&in); e != nil {
			return nil, e
		}
		email := strings.ToLower(strings.TrimSpace(in.Email))
		var u User
		var h string
		e := q.tx.QueryRow(q, `SELECT id,email,role,password_hash FROM users WHERE email=$1`, email).Scan(&u.ID, &u.Email, &u.Role, &h)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if h == "" {
			h = "$2a$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW"
		}
		if bcrypt.CompareHashAndPassword([]byte(h), []byte(in.Password)) != nil || u.ID == "" {
			return nil, &problem{401, "credentials", "Неверный email или пароль"}
		}
		return a.startSession(q, u)
	})
	a.route("POST /api/auth/logout", "session", func(q *request) (any, error) {
		c, _ := q.r.Cookie("meeteam_session")
		_, e := q.tx.Exec(q, "DELETE FROM sessions WHERE token_hash=$1", hash(c.Value))
		q.setCookie(&http.Cookie{Name: "meeteam_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		return map[string]bool{"ok": true}, e
	})
	a.route("GET /api/me/profile", "session", func(q *request) (any, error) {
		return one(q, "SELECT profile || jsonb_build_object('id',id,'has_avatar',avatar IS NOT NULL) FROM users WHERE id=$1", q.user.ID)
	})
	a.route("PUT /api/me/profile", "session", func(q *request) (any, error) {
		var p Profile
		if e := q.decode(&p); e != nil {
			return nil, e
		}
		if !p.valid() {
			return nil, bad("Укажите имя и хотя бы один навык из списка без повторов. Желаемая роль необязательна")
		}
		_, e := q.tx.Exec(q, "UPDATE users SET profile=$1 WHERE id=$2", jsonBytes(p), q.user.ID)
		return p, e
	})
	a.route("GET /api/profiles/{id}", "public", func(q *request) (any, error) {
		return one(q, `SELECT (profile-'contact') || jsonb_build_object('id',id,'has_avatar',avatar IS NOT NULL) FROM users WHERE id=$1`, q.r.PathValue("id"))
	})
	a.route("POST /api/me/avatar", "session", func(q *request) (any, error) {
		b, e := io.ReadAll(http.MaxBytesReader(q.w, q.r.Body, 512<<10))
		if e != nil {
			return nil, bad("Размер аватара — до 512 КБ")
		}
		cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil || (format != "png" && format != "jpeg") || cfg.Width > 2048 || cfg.Height > 2048 {
			return nil, bad("Нужен PNG или JPEG не более 2048×2048")
		}
		_, e = q.tx.Exec(q, "UPDATE users SET avatar=$1,avatar_type=$2 WHERE id=$3", b, "image/"+format, q.user.ID)
		return map[string]bool{"ok": true}, e
	})
	// Binary avatars have their own read-only handler, without exposing profile contact/email.
	a.mux.HandleFunc("GET /api/profiles/{id}/avatar", func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		var typ string
		e := a.DB.QueryRow(r.Context(), "SELECT avatar,avatar_type FROM users WHERE id=$1 AND avatar IS NOT NULL", r.PathValue("id")).Scan(&b, &typ)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", typ)
		_, _ = w.Write(b)
	})
	a.route("DELETE /api/me/account", "session", deleteAccount)
}
func requireProfile(q *request) error {
	var b []byte
	if e := q.tx.QueryRow(q, "SELECT profile FROM users WHERE id=$1", q.user.ID).Scan(&b); e != nil {
		return e
	}
	var p Profile
	if e := jsonUnmarshal(b, &p); e != nil {
		return e
	}
	if !p.valid() {
		return bad("Сначала заполните обязательные поля профиля")
	}
	return nil
}
func deleteAccount(q *request) (any, error) {
	var in struct{ Password string }
	if e := q.decode(&in); e != nil {
		return nil, e
	}
	var h string
	if e := q.tx.QueryRow(q, "SELECT password_hash FROM users WHERE id=$1", q.user.ID).Scan(&h); e != nil {
		return nil, e
	}
	if bcrypt.CompareHashAndPassword([]byte(h), []byte(in.Password)) != nil {
		return nil, bad("Неверный пароль")
	}
	teams, e := list(q, `SELECT jsonb_build_object('id',id) FROM teams WHERE captain_id=$1`, q.user.ID)
	if e != nil {
		return nil, e
	}
	for _, t := range teams {
		var next string
		e = q.tx.QueryRow(q, "SELECT user_id FROM team_members WHERE team_id=$1 AND user_id<>$2 ORDER BY user_id LIMIT 1", t["id"], q.user.ID).Scan(&next)
		if errors.Is(e, pgx.ErrNoRows) {
			_, e = q.tx.Exec(q, "DELETE FROM teams WHERE id=$1", t["id"])
		} else if e == nil {
			_, e = q.tx.Exec(q, "UPDATE teams SET captain_id=$1 WHERE id=$2", next, t["id"])
		}
		if e != nil {
			return nil, e
		}
	}
	if _, e = q.tx.Exec(q, "INSERT INTO deletion_receipts(user_hash) VALUES($1) ON CONFLICT DO NOTHING", hash(q.user.ID)); e != nil {
		return nil, e
	}
	if e = eraseBackups(); e != nil {
		return nil, e
	}
	_, e = q.tx.Exec(q, "DELETE FROM users WHERE id=$1", q.user.ID)
	q.setCookie(&http.Cookie{Name: "meeteam_session", Path: "/", MaxAge: -1, HttpOnly: true})
	return map[string]bool{"ok": true}, e
}
func passwordHash(s string) (string, error) {
	b, e := bcrypt.GenerateFromPassword([]byte(s), 12)
	return string(b), e
}

func (a *App) startSession(q *request, u User) (any, error) {
	if old, e := q.r.Cookie("meeteam_session"); e == nil {
		if _, e = q.tx.Exec(q, "DELETE FROM sessions WHERE token_hash=$1", hash(old.Value)); e != nil {
			return nil, e
		}
	}
	token, csrf := uid(), uid()
	_, e := q.tx.Exec(q, `INSERT INTO sessions VALUES($1,$2,$3,now()+interval '7 days')`, hash(token), u.ID, csrf)
	if e != nil {
		return nil, e
	}
	u.CSRF = csrf
	q.setCookie(&http.Cookie{Name: "meeteam_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.Origin, "https:"), SameSite: http.SameSiteLaxMode, MaxAge: 604800})
	return map[string]any{"user": u}, nil
}

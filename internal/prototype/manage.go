package prototype

import (
	"context"
	"errors"
	"fmt"
	"meeteam/internal/model"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func Setup() error {
	if _, e := os.Stat(".env"); e == nil {
		return errors.New(".env already exists; existing settings preserved")
	}
	b, e := os.ReadFile(".env.example")
	if e != nil {
		return e
	}
	s := strings.ReplaceAll(string(b), "local_meeteam", uid()) // Keep the DB URL and POSTGRES_PASSWORD identical.
	// ReplaceAll above uses the same random value for both occurrences.
	s = strings.Replace(s, "ADMIN_PASSWORD=\n", "ADMIN_PASSWORD="+uid()+"\n", 1)
	f, e := os.OpenFile(".env", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = f.WriteString(s)
	return e
}
func (a *App) Backup(ctx context.Context) (string, error) {
	dir := env("BACKUP_DIR", "data/backups")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	tx, e := a.DB.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); e != nil {
		return "", e
	}
	path := filepath.Join(dir, "meeteam-"+time.Now().UTC().Format("20060102T150405.000000000")+".dump")
	cmd := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--no-owner", "--file", path, "--dbname", os.Getenv("DATABASE_URL"))
	cmd.Env = append(os.Environ(), "PGDATABASE="+os.Getenv("DATABASE_URL"))
	if out, e := cmd.CombinedOutput(); e != nil {
		return "", fmt.Errorf("pg_dump failed: %w (%s)", e, out)
	}
	if e = os.Chmod(path, 0600); e != nil {
		return "", e
	}
	return path, tx.Commit(ctx)
}
func Restore(ctx context.Context, path string, confirmed bool) error {
	if !confirmed {
		return errors.New("restore replaces database contents; stop api/worker and pass --confirm")
	}
	if path == "" {
		return errors.New("specify backup path")
	}
	cmd := exec.CommandContext(ctx, "pg_restore", "--clean", "--if-exists", "--no-owner", "--exit-on-error", "--dbname", os.Getenv("DATABASE_URL"), path)
	out, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("pg_restore failed: %w (%s)", e, out)
	}
	return nil
}
func eraseBackups() error {
	dir := env("BACKUP_DIR", "data/backups")
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "meeteam-") && strings.HasSuffix(entry.Name(), ".dump") {
			if e = os.Remove(filepath.Join(dir, entry.Name())); e != nil {
				return e
			}
		}
	}
	return nil
}
func (a *App) Seed(ctx context.Context) error {
	tx, e := a.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); e != nil {
		return e
	}
	event := model.Event{IsTest: true, ID: "demo:team-hackathon", SourceID: "demo", SourceName: "Демонстрационные данные", SourceEventID: "team-hackathon", Title: "Демо-хакатон: город будущего", Description: "Вымышленное событие только для проверки сценария формирования команды. Не является реальным анонсом.", StartPrecision: "date", OfficialURL: "https://example.org/meeteam-demo", SourceURL: "https://example.org/meeteam-demo", Format: "online", Organizer: "Демонстрация Meeteam"}
	start := time.Now().UTC().Add(30 * 24 * time.Hour)
	event.StartAt = &start
	event.FirstSeenAt = time.Now().UTC()
	event.LastSeenAt = event.FirstSeenAt
	if _, e = tx.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2) ON CONFLICT DO NOTHING", event.ID, jsonBytes(event)); e != nil {
		return e
	}
	second := event
	second.ID = "demo:second-hackathon"
	second.SourceEventID = "second-hackathon"
	second.Title = "Демо-хакатон: открытые данные"
	second.OfficialURL = "https://example.org/meeteam-second-demo"
	second.SourceURL = second.OfficialURL
	second.Tags = []string{"Go", "Открытые данные"}
	if _, e = tx.Exec(ctx, "INSERT INTO events(id,data) VALUES($1,$2) ON CONFLICT DO NOTHING", second.ID, jsonBytes(second)); e != nil {
		return e
	}
	pass := os.Getenv("DEMO_PASSWORD")
	if pass == "" {
		return errors.New("set DEMO_PASSWORD for explicit seed accounts")
	}
	h, e := passwordHash(pass)
	if e != nil {
		return e
	}
	for _, name := range []string{"captain", "candidate", "participant"} {
		p := Profile{Name: "Демо: " + name, Role: "Backend", Skills: []string{"Go", "PostgreSQL"}, Experience: "Учебный проект", Description: "Вымышленный профиль для демонстрации", Contact: "@demo_" + name}
		if _, e = tx.Exec(ctx, "INSERT INTO users(id,email,password_hash,profile) VALUES($1,$2,$3,$4) ON CONFLICT(email) DO NOTHING", "demo-"+name, name+"@demo.meeteam.local", h, jsonBytes(p)); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

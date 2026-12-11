package inspiration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"cliff/internal/httpx"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type testEnv struct {
	svc    *Service
	db     *store.DB
	ownerA string
	ownerB string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, account := range []struct{ id, username string }{
		{"owner-a", "owner_a"},
		{"owner-b", "owner_b"},
	} {
		if _, err := db.Exec(
			"INSERT INTO accounts(id, username, password_hash, created_at) VALUES($1, $2, 'hash', '2026-12-03T00:00:00Z')",
			account.id, account.username); err != nil {
			t.Fatal(err)
		}
	}
	return &testEnv{svc: New(db), db: db, ownerA: "owner-a", ownerB: "owner-b"}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("期望业务错误，得到 %v", err)
	}
	return businessError.Code
}

func TestInspirationAuditFields(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	item, err := env.svc.Create(ctx, env.ownerA, "审计灵感", nil)
	if err != nil {
		t.Fatal(err)
	}
	var createdBy, updatedBy, createdAt, updatedAt string
	read := func() (string, string, string, string) {
		t.Helper()
		var values [4]string
		if err := env.db.QueryRow(`
			SELECT created_by, updated_by, created_at, updated_at FROM inspirations WHERE id = $1`, item.ID).
			Scan(&values[0], &values[1], &values[2], &values[3]); err != nil {
			t.Fatal(err)
		}
		return values[0], values[1], values[2], values[3]
	}
	createdBy, updatedBy, createdAt, updatedAt = read()
	if createdBy != env.ownerA || updatedBy != env.ownerA || createdAt != item.CreatedAt || updatedAt != item.UpdatedAt {
		t.Fatalf("创建审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
	if _, err := env.db.Exec(
		"UPDATE inspirations SET updated_at = '2000-01-01T00:00:00Z', updated_by = $2 WHERE id = $1", item.ID, env.ownerB); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Update(ctx, env.ownerA, item.ID, "更新后的灵感", nil); err != nil {
		t.Fatal(err)
	}
	createdBy, updatedBy, createdAt, updatedAt = read()
	if createdBy != env.ownerA || updatedBy != env.ownerA || createdAt != item.CreatedAt || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
}

func TestInspirationCRUDAndOwnership(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	item, err := env.svc.Create(ctx, env.ownerA, "  一个画面，一句没来由的对话。  ",
		[]string{" 人物 ", "", "结构", "人物"})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID == "" || item.Content != "一个画面，一句没来由的对话。" ||
		len(item.Tags) != 2 || item.Tags[0] != "人物" || item.Tags[1] != "结构" {
		t.Fatalf("item = %+v", item)
	}
	if item.CreatedAt == "" || item.UpdatedAt == "" {
		t.Fatalf("时间戳缺失: %+v", item)
	}

	list, err := env.svc.List(ctx, env.ownerA)
	if err != nil || len(list) != 1 || list[0].ID != item.ID {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if other, err := env.svc.List(ctx, env.ownerB); err != nil || len(other) != 0 {
		t.Fatalf("他人列表 = %+v, err = %v", other, err)
	}

	if _, err := env.svc.Get(ctx, env.ownerA, item.ID); err != nil {
		t.Fatalf("本人获取失败: %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerB, item.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权应 403，得到 %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, "missing"); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("不存在应 404，得到 %v", err)
	}

	updated, err := env.svc.Update(ctx, env.ownerA, item.ID, "改过的正文", []string{"新标签"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Content != "改过的正文" || len(updated.Tags) != 1 || updated.Tags[0] != "新标签" ||
		updated.CreatedAt != item.CreatedAt || updated.UpdatedAt == "" {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := env.svc.Update(ctx, env.ownerB, item.ID, "越权", nil); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权更新应 403，得到 %v", err)
	}
	if _, err := env.svc.Update(ctx, env.ownerA, "missing", "正文", nil); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("更新不存在应 404，得到 %v", err)
	}

	if err := env.svc.Delete(ctx, env.ownerB, item.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权删除应 403，得到 %v", err)
	}
	if err := env.svc.Delete(ctx, env.ownerA, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, item.ID); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("删除后应 404，得到 %v", err)
	}
	if err := env.svc.Delete(ctx, env.ownerA, item.ID); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("重复删除应 404，得到 %v", err)
	}
}

func TestInspirationValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	if _, err := env.svc.Create(ctx, env.ownerA, "  ", nil); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("空正文应 400，得到 %v", err)
	}
	if _, err := env.svc.Create(ctx, env.ownerA, strings.Repeat("字", maxContentRunes+1), nil); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("超长正文应 400，得到 %v", err)
	}
	if _, err := env.svc.Create(ctx, env.ownerA, "正文", []string{strings.Repeat("标", maxTagRunes+1)}); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("超长标签应 400，得到 %v", err)
	}
	manyTags := make([]string, maxTags+1)
	for i := range manyTags {
		manyTags[i] = strings.Repeat("标", i+1)
	}
	if _, err := env.svc.Create(ctx, env.ownerA, "正文", manyTags); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("标签过多应 400，得到 %v", err)
	}

	item, err := env.svc.Create(ctx, env.ownerA, strings.Repeat("字", maxContentRunes), nil)
	if err != nil {
		t.Fatalf("边界正文应通过: %v", err)
	}
	if item.Tags == nil {
		t.Fatal("空标签应返回空数组而不是 null")
	}
	if _, err := env.svc.Update(ctx, env.ownerA, item.ID, "", nil); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("更新空正文应 400，得到 %v", err)
	}
}

func TestListOrdersByUpdatedAtDesc(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	first, err := env.svc.Create(ctx, env.ownerA, "第一条", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.svc.Create(ctx, env.ownerA, "第二条", nil)
	if err != nil {
		t.Fatal(err)
	}
	third, err := env.svc.Create(ctx, env.ownerA, "第三条", nil)
	if err != nil {
		t.Fatal(err)
	}
	for id, timestamp := range map[string]string{
		first.ID:  "2026-12-01T00:00:00Z",
		second.ID: "2026-12-03T00:00:00Z",
		third.ID:  "2026-12-02T00:00:00Z",
	} {
		if _, err := env.db.Exec(
			"UPDATE inspirations SET updated_at = $1 WHERE id = $2", timestamp, id); err != nil {
			t.Fatal(err)
		}
	}
	list, err := env.svc.List(ctx, env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].ID != second.ID || list[1].ID != third.ID || list[2].ID != first.ID {
		t.Fatalf("排序 = %+v", list)
	}
}

func TestTagsReadFailureIsNotTreatedAsEmpty(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	item, err := env.svc.Create(ctx, env.ownerA, "正文", []string{"标签"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(
		"UPDATE inspirations SET tags_json = 'not-json' WHERE id = $1", item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.List(ctx, env.ownerA); err == nil {
		t.Fatal("tags_json 损坏时应返回错误，不能当作空值")
	}
}

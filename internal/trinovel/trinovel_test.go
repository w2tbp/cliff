package trinovel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"cliff/internal/ai"
	"cliff/internal/httpx"
	"cliff/internal/inspiration"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type fakeAI struct {
	connection    ai.Connection
	connectionErr error
	chatErr       error
	replies       []ai.Reply
	calls         int
	prompts       []string
	jsonFlags     []bool
}

func (f *fakeAI) Connection(ctx context.Context, userID string) (ai.Connection, error) {
	if f.connectionErr != nil {
		return ai.Connection{}, f.connectionErr
	}
	return f.connection, nil
}

func (f *fakeAI) Chat(ctx context.Context, connection ai.Connection, system, user string, maxTokens int, jsonOutput bool) (ai.Reply, error) {
	f.calls++
	f.prompts = append(f.prompts, user)
	f.jsonFlags = append(f.jsonFlags, jsonOutput)
	if f.chatErr != nil {
		return ai.Reply{}, f.chatErr
	}
	if len(f.replies) == 0 {
		return ai.Reply{}, errors.New("fakeAI: 没有预置回复")
	}
	reply := f.replies[0]
	f.replies = f.replies[1:]
	return reply, nil
}

type testEnv struct {
	svc       *Service
	fragments *inspiration.Service
	db        *store.DB
	fake      *fakeAI
	ownerA    string
	ownerB    string
}

func newTestEnv(t *testing.T, replies ...ai.Reply) *testEnv {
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
	fake := &fakeAI{connection: ai.Connection{Endpoint: ai.Endpoint{Model: "test-model"}}, replies: replies}
	fragments := inspiration.New(db)
	return &testEnv{
		svc:       New(db, fragments, fake),
		fragments: fragments,
		db:        db,
		fake:      fake,
		ownerA:    "owner-a",
		ownerB:    "owner-b",
	}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("期望业务错误，得到 %v", err)
	}
	return businessError.Code
}

func TestDrawWithoutAndWithFragment(t *testing.T) {
	env := newTestEnv(t, ai.Reply{Content: `{"protagonist":"沈晚舟","words":["铜镜","梅雨","退潮"]}`})
	ctx := context.Background()

	idea, err := env.svc.Draw(ctx, env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if idea.Fragment != nil {
		t.Fatalf("没有碎片时应为 null: %+v", idea)
	}
	if idea.Protagonist != "沈晚舟" || len(idea.Words) != 3 || idea.Words[2] != "退潮" {
		t.Fatalf("idea = %+v", idea)
	}
	if env.fake.calls != 1 || !env.fake.jsonFlags[0] {
		t.Fatalf("调用次数 = %d, json = %v", env.fake.calls, env.fake.jsonFlags)
	}

	created, err := env.fragments.Create(ctx, env.ownerA, "  雨夜，旧车站的灯一闪一灭。  ", []string{"画面"})
	if err != nil {
		t.Fatal(err)
	}
	env.fake.replies = []ai.Reply{{Content: `{"protagonist":"顾行","words":["站台","锈","回声"]}`}}
	idea, err = env.svc.Draw(ctx, env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if idea.Fragment == nil || idea.Fragment.ID != created.ID || idea.Fragment.Content != created.Content {
		t.Fatalf("碎片 = %+v, want id=%s", idea.Fragment, created.ID)
	}

	env.fake.replies = []ai.Reply{{Content: `{"protagonist":"顾行","words":["站台","锈","回声"]}`}}
	idea, err = env.svc.Draw(ctx, env.ownerB)
	if err != nil {
		t.Fatal(err)
	}
	if idea.Fragment != nil {
		t.Fatalf("不应取到他人碎片: %+v", idea.Fragment)
	}
}

func TestDrawRepairsInvalidOutput(t *testing.T) {
	env := newTestEnv(t,
		ai.Reply{Content: `{"protagonist":"林","words":["甲","甲"]}`},
		ai.Reply{Content: `{"protagonist":"沈晚舟","words":["铜镜","梅雨","退潮"]}`},
	)
	idea, err := env.svc.Draw(context.Background(), env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if idea.Protagonist != "沈晚舟" || len(idea.Words) != 3 {
		t.Fatalf("idea = %+v", idea)
	}
	if env.fake.calls != 2 {
		t.Fatalf("调用次数 = %d, want 2", env.fake.calls)
	}
	if !strings.Contains(env.fake.prompts[1], "校验问题") ||
		!strings.Contains(env.fake.prompts[1], "词语必须恰好 3 个") {
		t.Fatalf("修复提示 = %s", env.fake.prompts[1])
	}
}

func TestDrawRejectsMalformedJSON(t *testing.T) {
	env := newTestEnv(t,
		ai.Reply{Content: "```json\n{\"protagonist\":\"沈晚舟\"}\n```"},
		ai.Reply{Content: `{"protagonist":"沈晚舟","words":["铜镜","梅雨","退潮"]}`},
	)
	idea, err := env.svc.Draw(context.Background(), env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if idea.Protagonist != "沈晚舟" {
		t.Fatalf("idea = %+v", idea)
	}
	if !strings.Contains(env.fake.prompts[1], "输出不是合法的 JSON 对象") {
		t.Fatalf("修复提示 = %s", env.fake.prompts[1])
	}
}

func TestDrawInvalidOutputFailsAfterRepair(t *testing.T) {
	invalid := ai.Reply{Content: `{"protagonist":"沈晚舟","words":["铜镜","梅雨"]}`}
	env := newTestEnv(t, invalid, invalid)
	if _, err := env.svc.Draw(context.Background(), env.ownerA); errorCode(t, err) != "TRINOVEL_INVALID" {
		t.Fatalf("应返回 TRINOVEL_INVALID，得到 %v", err)
	}
	if env.fake.calls != maxRepairs+1 {
		t.Fatalf("调用次数 = %d, want %d", env.fake.calls, maxRepairs+1)
	}
}

func TestDrawPropagatesMissingModelKey(t *testing.T) {
	env := newTestEnv(t)
	env.fake.connectionErr = httpx.BadRequest("NO_MODEL_KEY", "请先在模型设置中填写 API Key")
	if _, err := env.svc.Draw(context.Background(), env.ownerA); errorCode(t, err) != "NO_MODEL_KEY" {
		t.Fatalf("应返回 NO_MODEL_KEY，得到 %v", err)
	}
	if env.fake.calls != 0 {
		t.Fatalf("没有 Key 时不应调用模型，calls = %d", env.fake.calls)
	}
}

func TestNovelCRUDAndOwnership(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	first, err := env.svc.Create(ctx, env.ownerA, createInput{
		Protagonist: "  沈晚舟  ",
		Words:       []string{" 铜镜 ", "梅雨", "退潮"},
		Fragment:    &Fragment{ID: "frag-1", Content: "  雨夜，旧车站。  "},
		Content:     "  沈晚舟在梅雨里擦亮铜镜，屋外正在退潮。  ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.Protagonist != "沈晚舟" ||
		len(first.Words) != 3 || first.Words[0] != "铜镜" ||
		first.Fragment == nil || first.Fragment.ID != "frag-1" || first.Fragment.Content != "雨夜，旧车站。" ||
		first.Content != "沈晚舟在梅雨里擦亮铜镜，屋外正在退潮。" {
		t.Fatalf("first = %+v", first)
	}
	if first.CreatedAt == "" || first.UpdatedAt == "" {
		t.Fatalf("时间戳缺失: %+v", first)
	}

	second, err := env.svc.Create(ctx, env.ownerA, createInput{
		Protagonist: "顾行",
		Words:       []string{"站台", "锈", "回声"},
		Content:     "顾行在站台听见锈蚀的回声。",
	})
	if err != nil {
		t.Fatal(err)
	}

	list, err := env.svc.List(ctx, env.ownerA)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("列表顺序 = %+v", list)
	}
	if other, err := env.svc.List(ctx, env.ownerB); err != nil || len(other) != 0 {
		t.Fatalf("他人列表 = %+v, err = %v", other, err)
	}

	if _, err := env.svc.Get(ctx, env.ownerB, first.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权应 403，得到 %v", err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, "missing"); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("不存在应 404，得到 %v", err)
	}

	updated, err := env.svc.Update(ctx, env.ownerA, first.ID, "  改过的正文  ")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Content != "改过的正文" || updated.CreatedAt != first.CreatedAt ||
		updated.Protagonist != first.Protagonist || updated.Fragment == nil || updated.Fragment.ID != "frag-1" {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := env.svc.Update(ctx, env.ownerB, first.ID, "越权"); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权更新应 403，得到 %v", err)
	}
	if _, err := env.svc.Update(ctx, env.ownerA, "missing", "正文"); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("更新不存在应 404，得到 %v", err)
	}

	if err := env.svc.Delete(ctx, env.ownerB, first.ID); errorCode(t, err) != "FORBIDDEN" {
		t.Fatalf("越权删除应 403，得到 %v", err)
	}
	if err := env.svc.Delete(ctx, env.ownerA, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Get(ctx, env.ownerA, first.ID); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("删除后应 404，得到 %v", err)
	}
	if err := env.svc.Delete(ctx, env.ownerA, first.ID); errorCode(t, err) != "NOT_FOUND" {
		t.Fatalf("重复删除应 404，得到 %v", err)
	}
}

func TestNovelKeepsFragmentSnapshotAfterDeletion(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	fragment, err := env.fragments.Create(ctx, env.ownerA, "一句没来由的对话。", nil)
	if err != nil {
		t.Fatal(err)
	}
	novel, err := env.svc.Create(ctx, env.ownerA, createInput{
		Protagonist: "顾行",
		Words:       []string{"甲", "乙", "丙"},
		Fragment:    &Fragment{ID: fragment.ID, Content: fragment.Content},
		Content:     "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.fragments.Delete(ctx, env.ownerA, fragment.ID); err != nil {
		t.Fatal(err)
	}
	fetched, err := env.svc.Get(ctx, env.ownerA, novel.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetched.Fragment == nil || fetched.Fragment.ID != fragment.ID ||
		fetched.Fragment.Content != "一句没来由的对话。" {
		t.Fatalf("碎片快照 = %+v", fetched.Fragment)
	}
}

func TestNovelValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	valid := func() createInput {
		return createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Content: "正文"}
	}

	testCases := []struct {
		name  string
		input createInput
	}{
		{"空正文", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Content: "  "}},
		{"超长正文", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Content: strings.Repeat("字", maxContentRunes+1)}},
		{"主人公过短", createInput{Protagonist: "林", Words: []string{"甲", "乙", "丙"}, Content: "正文"}},
		{"主人公过长", createInput{Protagonist: strings.Repeat("名", maxProtagonistRunes+1), Words: []string{"甲", "乙", "丙"}, Content: "正文"}},
		{"词语不足", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙"}, Content: "正文"}},
		{"词语过多", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙", "丁"}, Content: "正文"}},
		{"词语重复", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "甲", "丙"}, Content: "正文"}},
		{"词语过长", createInput{Protagonist: "沈晚舟", Words: []string{strings.Repeat("词", maxWordRunes+1), "乙", "丙"}, Content: "正文"}},
		{"词语为空", createInput{Protagonist: "沈晚舟", Words: []string{"  ", "乙", "丙"}, Content: "正文"}},
		{"碎片缺正文", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Fragment: &Fragment{ID: "f"}, Content: "正文"}},
		{"碎片缺 id", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Fragment: &Fragment{Content: "碎片"}, Content: "正文"}},
		{"碎片正文过长", createInput{Protagonist: "沈晚舟", Words: []string{"甲", "乙", "丙"}, Fragment: &Fragment{ID: "f", Content: strings.Repeat("碎", maxFragmentRunes+1)}, Content: "正文"}},
	}
	for _, testCase := range testCases {
		if _, err := env.svc.Create(ctx, env.ownerA, testCase.input); errorCode(t, err) != "INVALID_INPUT" {
			t.Fatalf("%s 应 400，得到 %v", testCase.name, err)
		}
	}

	input := valid()
	input.Content = strings.Repeat("字", maxContentRunes)
	if _, err := env.svc.Create(ctx, env.ownerA, input); err != nil {
		t.Fatalf("边界正文应通过: %v", err)
	}

	novel, err := env.svc.Create(ctx, env.ownerA, valid())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Update(ctx, env.ownerA, novel.ID, "  "); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("更新空正文应 400，得到 %v", err)
	}
}

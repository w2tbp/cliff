package analysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cliff/internal/httpx"
	"cliff/internal/manuscript"
)

type SceneCatalog struct {
	Scenes   []SceneView `json:"scenes"`
	Warnings []string    `json:"warnings"`
}

type plannedScene struct {
	analysis SceneAnalysis
	segments []Segment
	open     bool
}

func (s *Service) buildScenePlan(ctx context.Context, bookID string) ([]manuscript.Chapter, []plannedScene, []string, error) {
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return nil, nil, nil, err
	}
	analyses, err := s.repo.latestSuccessfulAnalyses(ctx, bookID)
	if err != nil {
		return nil, nil, nil, err
	}
	byChapter := make(map[string]chapterAnalysisRow, len(analyses))
	for _, analysis := range analyses {
		byChapter[analysis.ChapterID] = analysis
	}
	plans := make([]plannedScene, 0)
	warnings := make([]string, 0)
	for _, chapter := range chapters {
		row, ok := byChapter[chapter.ID]
		if !ok || row.ChapterSHA != chapter.ContentSHA {
			continue
		}
		var result ChapterResult
		if err := json.Unmarshal([]byte(row.ResultJSON), &result); err != nil {
			continue
		}
		chapterLabel := fmt.Sprintf("第 %d 章《%s》", chapter.Position, chapter.Title)
		for _, warning := range result.Warnings {
			warnings = append(warnings, chapterLabel+"："+warning)
		}
		for i, scene := range result.Scenes {
			segment := Segment{ChapterID: chapter.ID, StartOffset: scene.StartOffset, EndOffset: scene.EndOffset}
			if len(plans) > 0 && plans[len(plans)-1].open && scene.BridgeFromPrevious {
				last := &plans[len(plans)-1]
				last.analysis = mergeAnalysis(last.analysis, scene.SceneAnalysis)
				last.segments = append(last.segments, segment)
				last.open = scene.OpenToNext
				continue
			}
			if i == 0 && len(plans) > 0 && plans[len(plans)-1].open {
				warnings = append(warnings, chapterLabel+"：上一章悬空场景未被承接，保持独立")
			}
			plans = append(plans, plannedScene{
				analysis: scene.SceneAnalysis,
				segments: []Segment{segment},
				open:     scene.OpenToNext,
			})
		}
	}
	return chapters, plans, warnings, nil
}

func (s *Service) rebuildScenes(ctx context.Context, actorID, bookID string) error {
	chapters, plans, _, err := s.buildScenePlan(ctx, bookID)
	if err != nil {
		return err
	}
	existing, err := s.repo.listScenes(ctx, bookID)
	if err != nil {
		return err
	}
	currentChapters := make(map[string]struct{}, len(chapters))
	for _, chapter := range chapters {
		currentChapters[chapter.ID] = struct{}{}
	}
	preserved := make([]sceneRow, 0)
	replaced := make([]string, 0)
	for _, scene := range existing {
		var segments []Segment
		if err := json.Unmarshal([]byte(scene.SegmentsJSON), &segments); err != nil {
			replaced = append(replaced, scene.ID)
			continue
		}
		keep := len(segments) > 0
		for _, segment := range segments {
			if _, ok := currentChapters[segment.ChapterID]; ok {
				keep = false
				break
			}
		}
		if keep {
			preserved = append(preserved, scene)
		} else {
			replaced = append(replaced, scene.ID)
		}
	}

	now := formatTime()
	newScenes := make([]sceneRow, 0, len(plans))
	for i, plan := range plans {
		segmentsJSON, err := json.Marshal(plan.segments)
		if err != nil {
			return err
		}
		analysisJSON, err := json.Marshal(plan.analysis)
		if err != nil {
			return err
		}
		sourceSHA := sceneSourceSHA(plan.segments, plan.analysis)
		newScenes = append(newScenes, sceneRow{
			ID: uuid.NewString(), BookID: bookID, Ordinal: i + 1,
			Title: plan.analysis.Title, Type: plan.analysis.Type,
			SegmentsJSON: string(segmentsJSON), AnalysisJSON: string(analysisJSON),
			SourceSHA: sourceSHA, CreatedAt: now,
		})
	}
	for i := range preserved {
		preserved[i].Ordinal = len(newScenes) + i + 1
	}
	return s.repo.rebuildScenes(ctx, bookID, replaced, newScenes, preserved, actorID, now)
}

func sceneSourceSHA(segments []Segment, analysis SceneAnalysis) string {
	payload, _ := json.Marshal(struct {
		Segments []Segment     `json:"segments"`
		Analysis SceneAnalysis `json:"analysis"`
	}{Segments: segments, Analysis: analysis})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func (s *Service) Scenes(ctx context.Context, bookID string) (SceneCatalog, error) {
	rows, err := s.repo.listScenes(ctx, bookID)
	if err != nil {
		return SceneCatalog{}, err
	}
	_, _, warnings, err := s.buildScenePlan(ctx, bookID)
	if err != nil {
		return SceneCatalog{}, err
	}
	catalog := SceneCatalog{Scenes: make([]SceneView, 0, len(rows)), Warnings: warnings}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return SceneCatalog{}, err
	}
	chapterIndex := make(map[string]manuscript.Chapter, len(chapters))
	for _, chapter := range chapters {
		chapterIndex[chapter.ID] = chapter
	}
	for _, row := range rows {
		view, err := s.sceneView(ctx, bookID, row, chapterIndex, nil)
		if err != nil {
			return SceneCatalog{}, err
		}
		catalog.Scenes = append(catalog.Scenes, view)
	}
	sort.Slice(catalog.Scenes, func(i, j int) bool {
		return catalog.Scenes[i].Ordinal < catalog.Scenes[j].Ordinal
	})
	return catalog, nil
}

func (s *Service) Scene(ctx context.Context, bookID, sceneID string) (SceneView, error) {
	row, found, err := s.repo.findScene(ctx, bookID, sceneID)
	if err != nil {
		return SceneView{}, err
	}
	if !found {
		return SceneView{}, httpx.NotFound("NOT_FOUND", "场景不存在")
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return SceneView{}, err
	}
	chapterIndex := make(map[string]manuscript.Chapter, len(chapters))
	for _, chapter := range chapters {
		chapterIndex[chapter.ID] = chapter
	}
	return s.sceneView(ctx, bookID, row, chapterIndex, nil)
}

func (s *Service) sceneView(ctx context.Context, bookID string, row sceneRow,
	chapterIndex map[string]manuscript.Chapter, contents map[string]string) (SceneView, error) {
	if contents == nil {
		contents = make(map[string]string)
	}
	var segments []Segment
	if err := json.Unmarshal([]byte(row.SegmentsJSON), &segments); err != nil {
		return SceneView{}, err
	}
	var analysis SceneAnalysis
	if err := json.Unmarshal([]byte(row.AnalysisJSON), &analysis); err != nil {
		return SceneView{}, err
	}
	edited := false
	editStale := false
	overridesJSON, baseSHA, found, err := s.repo.getEdit(ctx, row.ID)
	if err != nil {
		return SceneView{}, err
	}
	if found {
		if baseSHA != row.SourceSHA {
			editStale = true
		} else {
			var overrides SceneOverrides
			if err := json.Unmarshal([]byte(overridesJSON), &overrides); err != nil {
				return SceneView{}, err
			}
			analysis = analysis.applyOverrides(overrides)
			edited = true
		}
	}
	view := SceneView{
		ID: row.ID, Ordinal: row.Ordinal, Type: analysis.Type,
		Segments: make([]SegmentView, 0, len(segments)), Analysis: analysis,
		Edited: edited, EditStale: editStale, SourceSHA: row.SourceSHA,
	}
	for _, segment := range segments {
		segmentView := SegmentView{
			ChapterID: segment.ChapterID, StartOffset: segment.StartOffset, EndOffset: segment.EndOffset,
		}
		if chapter, ok := chapterIndex[segment.ChapterID]; ok {
			segmentView.Linked = true
			segmentView.ChapterTitle = chapter.Title
			segmentView.Position = chapter.Position
			segmentView.CharCount = segment.EndOffset - segment.StartOffset
			if contents != nil {
				content, loaded := contents[chapter.ID]
				if !loaded {
					loadedContent, err := s.manuscript.ChapterContent(ctx, bookID, chapter.ID)
					if err == nil {
						content = loadedContent.Content
						contents[chapter.ID] = content
					}
				}
				if content != "" && segment.StartOffset >= 0 && segment.EndOffset <= len(content) {
					segmentView.CharCount = utf8.RuneCountInString(content[segment.StartOffset:segment.EndOffset])
				}
			}
		} else {
			segmentView.CharCount = segment.EndOffset - segment.StartOffset
		}
		view.Segments = append(view.Segments, segmentView)
	}
	return view, nil
}

func (s *Service) UpdateSceneEdit(ctx context.Context, actorID, bookID, sceneID, baseSHA string, overrides SceneOverrides) (SceneView, error) {
	row, found, err := s.repo.findScene(ctx, bookID, sceneID)
	if err != nil {
		return SceneView{}, err
	}
	if !found {
		return SceneView{}, httpx.NotFound("NOT_FOUND", "场景不存在")
	}
	if strings.TrimSpace(baseSHA) == "" {
		return SceneView{}, httpx.BadRequest("INVALID_INPUT", "缺少场景基线 sha")
	}
	if baseSHA != row.SourceSHA {
		return SceneView{}, httpx.Conflict("EDIT_STALE", "场景已更新，请刷新后重试")
	}
	if err := overrides.validate(); err != nil {
		return SceneView{}, err
	}
	var analysis SceneAnalysis
	if err := json.Unmarshal([]byte(row.AnalysisJSON), &analysis); err != nil {
		return SceneView{}, err
	}
	if len(overrides.Events) > len(analysis.Events) || len(overrides.Characters) > len(analysis.Characters) {
		return SceneView{}, httpx.BadRequest("INVALID_INPUT", "事件或人物校正数量超出场景条目")
	}
	encoded, err := json.Marshal(overrides)
	if err != nil {
		return SceneView{}, err
	}
	if err := s.repo.putEdit(ctx, row.ID, string(encoded), baseSHA, formatTime(), actorID); err != nil {
		return SceneView{}, err
	}
	return s.sceneWithChapters(ctx, bookID, row)
}

func (s *Service) DeleteSceneEdit(ctx context.Context, bookID, sceneID string) (SceneView, error) {
	row, found, err := s.repo.findScene(ctx, bookID, sceneID)
	if err != nil {
		return SceneView{}, err
	}
	if !found {
		return SceneView{}, httpx.NotFound("NOT_FOUND", "场景不存在")
	}
	if err := s.repo.deleteEdit(ctx, row.ID); err != nil {
		return SceneView{}, err
	}
	return s.sceneWithChapters(ctx, bookID, row)
}

func (s *Service) sceneWithChapters(ctx context.Context, bookID string, row sceneRow) (SceneView, error) {
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return SceneView{}, err
	}
	chapterIndex := make(map[string]manuscript.Chapter, len(chapters))
	for _, chapter := range chapters {
		chapterIndex[chapter.ID] = chapter
	}
	return s.sceneView(ctx, bookID, row, chapterIndex, nil)
}

func formatTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}

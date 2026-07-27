package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/ledongthuc/pdf"
)

const (
	maxAnnouncementPDFBytes  = 8 << 20
	maxAnnouncementTextBytes = 2 << 20
)

func announcementNeedsBody(title string) bool {
	return containsAnyTerm(cleanEvidenceText(title),
		"业绩预告", "业绩快报", "减持", "增持", "回购", "立案", "处罚", "问询",
		"诉讼", "仲裁", "风险提示", "中标", "重大合同", "控制权变更", "并购", "重组")
}

func (a *App) fetchAnnouncementPDFText(ctx context.Context, endpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://www.cninfo.com.cn/")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("announcement PDF http %d", resp.StatusCode)
	}
	if resp.ContentLength > maxAnnouncementPDFBytes {
		return "", errors.New("announcement PDF exceeds size limit")
	}

	temporary, err := os.CreateTemp("", "stock-analysis-announcement-*.pdf")
	if err != nil {
		return "", err
	}
	path := temporary.Name()
	defer os.Remove(path)
	written, copyErr := io.Copy(temporary, io.LimitReader(resp.Body, maxAnnouncementPDFBytes+1))
	closeErr := temporary.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	if written > maxAnnouncementPDFBytes {
		return "", errors.New("announcement PDF exceeds size limit")
	}
	return readAnnouncementPDFText(path)
}

func readAnnouncementPDFText(path string) (string, error) {
	file, reader, err := pdf.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	plain, err := reader.GetPlainText()
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(plain, maxAnnouncementTextBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxAnnouncementTextBytes {
		return "", errors.New("announcement text exceeds size limit")
	}
	text := cleanEvidenceText(string(data))
	if len([]rune(strings.TrimSpace(text))) < 20 {
		return "", errors.New("announcement PDF has no readable text")
	}
	return text, nil
}

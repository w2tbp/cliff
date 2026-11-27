package com.cliff.manuscript;

import java.util.List;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class SplitRulesTest {
    private final SplitService splitter = new SplitService(null, null, null);

    @Test
    void chineseAndAsciiNumeralsAreParsed() {
        assertThat(SplitService.parseNumeral("12")).isEqualTo(12);
        assertThat(SplitService.parseNumeral("１２")).isEqualTo(12);
        assertThat(SplitService.parseNumeral("十")).isEqualTo(10);
        assertThat(SplitService.parseNumeral("十五")).isEqualTo(15);
        assertThat(SplitService.parseNumeral("二十")).isEqualTo(20);
        assertThat(SplitService.parseNumeral("一百零八")).isEqualTo(108);
        assertThat(SplitService.parseNumeral("一千二百")).isEqualTo(1200);
        assertThat(SplitService.parseNumeral("一万")).isEqualTo(10000);
        assertThat(SplitService.parseNumeral("两")).isEqualTo(2);
        assertThat(SplitService.parseNumeral("〇")).isEqualTo(0);
    }

    @Test
    void headingsAreRecognizedAndProseIsRejected() {
        String text = String.join("\n",
                "楔子",
                "第一章 初见",
                "第2章：重逢",
                "第一百零八章 大结局",
                "番外 她的婚礼",
                "第三章讲述了他的故事，这不是标题。",
                "正文里提到 第一章 的内容也不应成为标题");
        List<SplitService.Heading> headings = splitter.findHeadings(text);
        assertThat(headings).extracting(SplitService.Heading::title)
                .containsExactly("楔子", "第一章 初见", "第2章 重逢", "第一百零八章 大结局", "番外 她的婚礼");
        assertThat(headings.get(2).number()).isEqualTo(2);
        assertThat(headings.get(3).number()).isEqualTo(108);
    }

    @Test
    void volumeAndEnglishHeadingsAreRecognized() {
        String text = "第一卷 少年游\nChapter 12 The Return\n尾声";
        List<SplitService.Heading> headings = splitter.findHeadings(text);
        assertThat(headings).hasSize(3);
        assertThat(headings.get(0).title()).isEqualTo("第一卷 少年游");
        assertThat(headings.get(1).number()).isEqualTo(12);
        assertThat(headings.get(2).title()).isEqualTo("尾声");
    }
}
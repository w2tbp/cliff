import DOMPurify from "dompurify";
import { marked } from "marked";

marked.setOptions({ gfm: true, breaks: true });

export function renderMarkdown(source: string): string {
  const html = marked.parse(source, { async: false });
  const clean = DOMPurify.sanitize(html, {
    FORBID_TAGS: [
      "img",
      "picture",
      "video",
      "audio",
      "iframe",
      "form",
      "input",
      "button",
      "textarea",
      "select",
      "style",
      "template",
    ],
    FORBID_ATTR: ["style", "class", "id"],
  });
  const template = document.createElement("template");
  template.innerHTML = clean;
  template.content.querySelectorAll("a[href]").forEach((anchor) => {
    anchor.setAttribute("target", "_blank");
    anchor.setAttribute("rel", "noopener noreferrer");
  });
  return template.innerHTML;
}

const excerptCache = new Map<string, string>();

export function markdownExcerpt(source: string): string {
  const cached = excerptCache.get(source);
  if (cached !== undefined) return cached;
  const template = document.createElement("template");
  template.innerHTML = renderMarkdown(source);
  template.content
    .querySelectorAll("p, li, blockquote, pre, h1, h2, h3, h4, h5, h6, tr, br, hr")
    .forEach((element) => element.after(" "));
  const text = (template.content.textContent ?? "").replace(/\s+/g, " ").trim();
  if (excerptCache.size >= 500) excerptCache.clear();
  excerptCache.set(source, text);
  return text;
}

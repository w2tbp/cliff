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

const BLOCK_CONTAINERS = new Set([
  "UL",
  "OL",
  "BLOCKQUOTE",
  "TABLE",
  "THEAD",
  "TBODY",
  "TFOOT",
  "TR",
  "DIV",
]);

const PARAGRAPH_BLOCKS = new Set([
  "P",
  "H1",
  "H2",
  "H3",
  "H4",
  "H5",
  "H6",
  "PRE",
  "BLOCKQUOTE",
  "UL",
  "OL",
  "TABLE",
]);

function pushBreak(chunks: string[], count: 1 | 2) {
  let trailing = 0;
  for (let i = chunks.length - 1; i >= 0; i--) {
    const chunk = chunks[i];
    for (let j = chunk.length - 1; j >= 0; j--) {
      if (chunk[j] === "\n") {
        trailing++;
      } else {
        i = -1;
        break;
      }
    }
  }
  if (chunks.length === 0 || trailing >= count) return;
  chunks.push("\n".repeat(count - trailing));
}

function walkExcerpt(
  node: Node,
  chunks: string[],
  inPre: boolean,
  inListItem: boolean,
) {
  if (node.nodeType === Node.TEXT_NODE) {
    const raw = node.textContent ?? "";
    if (!raw) return;
    if (inPre) {
      chunks.push(raw.replace(/\r\n?/g, "\n"));
      return;
    }
    const parentTag =
      node.parentNode && node.parentNode.nodeType === Node.ELEMENT_NODE
        ? (node.parentNode as Element).tagName
        : "";
    if (
      !raw.trim() &&
      (parentTag === "" || BLOCK_CONTAINERS.has(parentTag))
    ) {
      return;
    }
    chunks.push(raw.replace(/\s+/g, " "));
    return;
  }

  if (node.nodeType !== Node.ELEMENT_NODE && node.nodeType !== Node.DOCUMENT_FRAGMENT_NODE) {
    return;
  }

  if (node.nodeType === Node.DOCUMENT_FRAGMENT_NODE) {
    node.childNodes.forEach((child) => walkExcerpt(child, chunks, false, false));
    return;
  }

  const el = node as Element;
  const tag = el.tagName;

  if (tag === "BR") {
    chunks.push("\n");
    return;
  }
  if (tag === "HR") {
    pushBreak(chunks, 2);
    return;
  }
  if (tag === "LI") {
    pushBreak(chunks, 1);
    const parent = el.parentElement;
    if (parent?.tagName === "OL") {
      const start = Number(parent.getAttribute("start") ?? "1") || 1;
      const index = Array.from(parent.children).indexOf(el);
      chunks.push(`${start + Math.max(0, index)}. `);
    } else {
      chunks.push("· ");
    }
    let firstElement = true;
    el.childNodes.forEach((child) => {
      if (
        firstElement &&
        child.nodeType === Node.ELEMENT_NODE &&
        (child as Element).tagName === "P"
      ) {
        firstElement = false;
        child.childNodes.forEach((grandChild) =>
          walkExcerpt(grandChild, chunks, false, true),
        );
        pushBreak(chunks, 1);
        return;
      }
      if (child.nodeType === Node.ELEMENT_NODE) {
        firstElement = false;
      }
      walkExcerpt(child, chunks, false, true);
    });
    pushBreak(chunks, 1);
    return;
  }
  if (tag === "TR") {
    pushBreak(chunks, 1);
    let cellIndex = 0;
    el.childNodes.forEach((child) => {
      if (
        child.nodeType === Node.ELEMENT_NODE &&
        ((child as Element).tagName === "TD" ||
          (child as Element).tagName === "TH")
      ) {
        if (cellIndex > 0) chunks.push(" · ");
        cellIndex++;
        child.childNodes.forEach((grandChild) =>
          walkExcerpt(grandChild, chunks, false, inListItem),
        );
      }
    });
    pushBreak(chunks, 1);
    return;
  }

  const isBlock = PARAGRAPH_BLOCKS.has(tag);
  if (isBlock) {
    pushBreak(chunks, inListItem ? 1 : 2);
  }
  const nextInPre = inPre || tag === "PRE";
  el.childNodes.forEach((child) =>
    walkExcerpt(child, chunks, nextInPre, inListItem),
  );
  if (isBlock) {
    pushBreak(chunks, inListItem ? 1 : 2);
  }
}

export function markdownExcerpt(source: string): string {
  const cached = excerptCache.get(source);
  if (cached !== undefined) return cached;
  const template = document.createElement("template");
  template.innerHTML = renderMarkdown(source);
  const chunks: string[] = [];
  walkExcerpt(template.content, chunks, false, false);
  const text = chunks
    .join("")
    .split("\n")
    .map((line) => line.trim())
    .join("\n")
    .replace(/^\n+|\n+$/g, "")
    .replace(/\n{3,}/g, "\n\n");
  if (excerptCache.size >= 500) excerptCache.clear();
  excerptCache.set(source, text);
  return text;
}

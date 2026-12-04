// The first and last sections of a unit: the timed walkthrough and the prompt to learn more with an LLM.
// No DOM access: the caller passes its element factory `h(tag, attrs, ...children)`, so node can test it.
// Every value goes in as a text node. Works as an ES module under node; build.py turns it into window.Explain.

export function walkthroughTitle(explain) {
  return "Explain it in 10 minutes (about " + explain.minutes + " min)";
}

export function walkthroughBlock(h, explain) {
  return h("ol", { class: "walkthrough" }, explain.steps.map((step) =>
    h("li", {}, step.title + " ", h("span", { class: "muted", text: "(" + step.minutes + " min)" }))));
}

// `copyButton(codeEl, text)` is the page's copy helper.
export function learnPromptBlock(h, text, copyButton) {
  const codeEl = h("code", { text });
  return h("div", { class: "learn-prompt" },
    h("p", { class: "muted", text: "Paste this into an LLM chat to be taught the pattern step by step." }),
    h("pre", { class: "flow", tabindex: "0" }, codeEl),
    h("p", { class: "example-actions" }, copyButton(codeEl, text)));
}

// Step 6, Explain back: the pitch prompt, then the rubric as a self-check list of checkboxes. `idPrefix` makes
// each checkbox id unique on the page. Nothing is stored and nothing is timed.
export function pitchBlock(h, pitch, idPrefix) {
  const items = pitch.rubric.map((line, i) => {
    const id = idPrefix + "-" + i;
    return h("li", {}, h("input", { type: "checkbox", id }), " ", h("label", { for: id, text: line }));
  });
  return h("div", { class: "pitch" },
    h("p", { class: "pitch-prompt", text: pitch.prompt }),
    h("p", { class: "muted", text: "Say it aloud, then tick what you covered." }),
    h("ul", { class: "rubric" }, items));
}

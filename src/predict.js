// Pure prediction logic: no DOM, no clock, no storage. Works as an ES module under node;
// build.py turns it into a classic script (window.Predict) for file:// pages.

// predict: {question, options:[{text, correct, why}]}; index: the option the reader picked.
export function gradePrediction(predict, index) {
  const correctIndex = predict.options.findIndex((o) => o.correct);
  return { correct: index === correctIndex, correctIndex };
}

// The last non-empty line of a recorded block, trimmed: the line that states the outcome.
export function outcomeLine(block) {
  const lines = block.split("\n").map((l) => l.trim()).filter(Boolean);
  return lines.length ? lines[lines.length - 1] : "";
}

// The words after a reveal, shared by the page and the live region: what was predicted, what the run recorded,
// and one plain verdict word.
export function feedback(predict, index, withoutBlock) {
  const correct = gradePrediction(predict, index).correct;
  return {
    predicted: "You predicted: " + predict.options[index].text + ".",
    recorded: "The recorded run: " + outcomeLine(withoutBlock) + ".",
    verdict: correct ? "Right" : "Not this time",
    correct,
  };
}

// The sentence the live region announces after a reveal.
export function announcement(predict, index, withoutBlock) {
  const f = feedback(predict, index, withoutBlock);
  return f.predicted + " " + f.recorded + " " + f.verdict + ".";
}

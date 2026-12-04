import { test } from "node:test";
import assert from "node:assert/strict";
import { gradePrediction, outcomeLine, feedback, announcement } from "./predict.js";

const predict = {
  question: "What does the reader get?",
  options: [
    { text: "The new value", correct: false, why: "a" },
    { text: "The old value", correct: true, why: "b" },
    { text: "An error", correct: false, why: "c" },
  ],
};
const without = "without quorums (N=3 W=1 R=1)\n  write acknowledged: true\n  read returned flag=off (version 1): stale\n";

test("grading finds the one correct option", () => {
  assert.deepEqual(gradePrediction(predict, 1), { correct: true, correctIndex: 1 });
  assert.deepEqual(gradePrediction(predict, 0), { correct: false, correctIndex: 1 });
});

test("outcome line is the last non-empty line, trimmed", () => {
  assert.equal(outcomeLine(without), "read returned flag=off (version 1): stale");
  assert.equal(outcomeLine(""), "");
});

test("feedback states the prediction, the recorded outcome and one verdict word", () => {
  assert.deepEqual(feedback(predict, 0, without), {
    predicted: "You predicted: The new value.",
    recorded: "The recorded run: read returned flag=off (version 1): stale.",
    verdict: "Not this time",
    correct: false,
  });
  assert.equal(feedback(predict, 1, without).verdict, "Right");
});

test("announcement joins the three parts", () => {
  assert.equal(
    announcement(predict, 0, without),
    "You predicted: The new value. The recorded run: read returned flag=off (version 1): stale. Not this time.",
  );
  assert.match(announcement(predict, 1, without), /\. Right\.$/);
});

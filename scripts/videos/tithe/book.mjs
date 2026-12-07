// The book the long-form videos make and revise (scripts/videos.mjs): A Tithe of Light, an invented science-fiction
// novel by an invented author. The outline, the Compendium and the drafted chapters of Part One live here and in the
// Markdown files beside this one. Everything is invented and written for these videos; nothing is taken from another book.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const text = (f) => readFileSync(join(here, f), "utf8");

export const TITLE = "A Tithe of Light";
export const AUTHOR = "Corwen Hale";
export const SUBTITLE = "A novel";
export const HOOK = "The sun is not dying. It is being put away.";
export const COLOR = "#5A4E7A"; // one of the cover palette's colours
export const DAILY_GOAL = 1000;

// Three parts, twelve chapters. `file` is the drafted text, when there is one; the rest are synopsis only.
export const PARTS = [
  { title: "Part One: The Ninth Waking", synopsis: "Ilse wakes, measures, and is told she is wrong.", target: 5000, chapters: [
    { title: "Thaw", synopsis: "Ilse Maravan wakes under the glacier for her ninth audit of the sun.", target: 1300, file: "01-thaw.md" },
    { title: "The Figure", synopsis: "Her measurement disagrees with the one the Office has published.", target: 1200, file: "02-the-figure.md" },
    { title: "Letters from Oriel", synopsis: "A dead daughter's letter, written for this waking, warns her off the Office.", target: 1000, file: "03-letters-from-oriel.md" },
    { title: "Port Lantern", synopsis: "The last ice-free harbour, and a Proctor who wants her quiet.", target: 1400, file: "04-port-lantern.md" },
  ] },
  { title: "Part Two: The Fall Sunward", synopsis: "Ninety days inward, with a pilot who has lost the part that matters.", target: 6000, chapters: [
    { title: "A Pilot with Gaps", synopsis: "Kasimir Vole agrees to fly her sunward and cannot say why.", target: 1500 },
    { title: "Ninety Days", synopsis: "The long fall inward; the Tithers aboard show themselves.", target: 1500 },
    { title: "Cinder Station", synopsis: "Three keepers, and forty years of records the Office never received.", target: 1500 },
    { title: "What the First Ship Did", synopsis: "Vole's cut memory returns: the first expedition woke the Sieve.", target: 1500 },
  ] },
  { title: "Part Three: The Sieve", synopsis: "The machines, close enough to touch, and what they are for.", target: 6000, chapters: [
    { title: "Skimming", synopsis: "They descend to the machines' orbit, where the sun fills half the sky.", target: 1500 },
    { title: "The Long Account", synopsis: "The Sieve is not feeding. It is thinning the star to last.", target: 1500 },
    { title: "A Trillion Years", synopsis: "Quell means to break the machine; Ilse must choose whether to help.", target: 1500 },
    { title: "The Tenth Measure", synopsis: "She goes home to report a sun that will outlive everyone.", target: 1500 },
  ] },
];
export const chapterText = (c) => (c.file ? text(c.file) : "");

// Chapter 2 holds a few things put there for the second video to revise. Leave them as they are, or change the video
// with them: the flabby sentence it cuts ("She felt a deep and profound sense of unease..."), the grain-ration
// paragraph it ghosts, the sentence it gives other wordings ("It was, in a sense, the only thing on Kessandry..."),
// "known to drift after long storage" (commented on) and "Numbers didn't." (rewritten).

// The Compendium: kind is one of character, place, org, item.
export const BIBLE = { name: "A Tithe of Light: Bible", description: "People, places and machines around the sun Thole." };
export const ENTITIES = [
  { kind: "character", name: "Ilse Maravan", sort_name: "Maravan, Ilse", color: "#3A3550", aliases: ["The Auditor"],
    summary: "Auditor of the Lumen Office. She sleeps thirty-nine years in every forty and has measured the sun nine times across 320 years.",
    body: "Wrote the procedure for the Measure herself, at the First Measure, and has never let anyone change a word of it.\n\n## What she carries\n\n- A slide rule, the same one for 320 years.\n- Oriel's letters, read alone, after the Measure, with the door shut.\n\n> I am the Office's figure. That is what I am for.\n" },
  { kind: "character", name: "Tobiah Quell", sort_name: "Quell, Tobiah", color: "#5A5A5A",
    summary: "Proctor of the Lumen Office, kept in his post by three centuries of rejuvenations. Each one cost him some memory, and he has stopped asking which." },
  { kind: "character", name: "Oriel Dace", sort_name: "Dace, Oriel", color: "#7A5A3A",
    summary: "Ilse's daughter, who refused the cold berths and died at ninety-one. She left a sealed letter for every waking her mother had still to come." },
  { kind: "character", name: "Kasimir Vole", sort_name: "Vole, Kasimir", color: "#3B5B7A",
    summary: "Sunward pilot, rebuilt to withstand hard burns. His memories of the first expedition were removed by court order." },
  { kind: "place", name: "Kessandry", color: "#4B6B7A",
    summary: "The settled world of Thole, eleven centuries from landfall. Ice is now permanent to the fortieth parallel." },
  { kind: "place", name: "Hollin Deep",
    summary: "The cold-berth vault under the Hollin glacier, where the auditors sleep. It was dug in rock; the ice arrived later." },
  { kind: "place", name: "Port Lantern",
    summary: "The last ice-free harbour, kept open by heat from under the bay. The one place on the surface the Office could not close." },
  { kind: "place", name: "Cinder Station",
    summary: "An observatory in close orbit around Thole, ninety days' fall from Kessandry. Its crew of three serve for life." },
  { kind: "org", name: "The Lumen Office",
    summary: "Keeper of the Measure, the yearly figure for the sun's output. The calendar, the grain ration and the law of settlement all follow from it." },
  { kind: "org", name: "The Tithers",
    summary: "A sect that holds the light is a debt, and that the machines have come to collect it. They forbid mirrors and lamps lit by day." },
  { kind: "item", name: "The Sieve",
    summary: "A ring of machines skimming Thole's surface, older than the colony by millions of years. It was dormant at landfall and woke 780 years later." },
  { kind: "item", name: "The Standard",
    summary: "A sealed instrument calibrated at the First Measure and never opened since. Every audit is taken against it, in front of witnesses." },
];

// What the first video types on camera. The first sentence of the book, and the orderly's answer.
export const TYPED_OPENING = "On the morning of her ninth waking, Ilse Maravan was told that the sun had lost another two percent, and that this was considered good news.";
export const TYPED_CONTINUATION = "“The surface is restricted, Auditor,” he said. “It has been for eleven years. The Office finds that people measure the sky for themselves, and their figures do not always agree with ours.”";

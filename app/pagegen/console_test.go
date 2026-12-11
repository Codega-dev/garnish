package pagegen

import (
	"regexp"
	"strings"
	"testing"
)

// The Training page's design round (training-console, round 2): the Console
// board is the run table over a vertical Stepper with one stage-<state> Card
// per workflow state, and the NewRun board is the dialog that files a run.
// The anatomy is the design's machine-readable contract (81 rows, one root
// per board: `page` on Console.html, `new-run-dialog` on NewRun.html; the
// thirteen stage-<state> cards are direct children of the stage-tabs
// Stepper), embedded here verbatim so the proof survives the design
// workspace.
//
// What this pins is what the builder can and cannot do with it: the boards
// translate to two pages, every row becomes a construction, and the 69
// things it reports for a person are exactly the three kinds the design
// carries that no widget field spells: commands (wires), prose "fields"
// (visibility and content rules), and table columns that name computed
// cells rather than entity fields. The page that was hand-built from this
// round (pages/training.glimmer.go and cards/training_*.glimmer.go) fills
// those gaps.
const consoleAnatomyJSON = `{
  "version": 1,
  "kind": "page",
  "rows": [
    {
      "n": 1,
      "id": "page",
      "widget": "inputs.Container",
      "variant": "Plain",
      "content": "none",
      "board": "Console.html",
      "layout": {
        "dir": "vertical",
        "gap": 4
      }
    },
    {
      "n": 2,
      "id": "header",
      "widget": "inputs.Container",
      "variant": "Plain",
      "content": "none",
      "board": "Console.html",
      "parent": "page",
      "layout": {
        "dir": "horizontal",
        "gap": 3
      }
    },
    {
      "n": 3,
      "id": "page-title",
      "widget": "inputs.Label",
      "content": "static",
      "board": "Console.html",
      "text": "Training",
      "parent": "header"
    },
    {
      "n": 4,
      "id": "new-run",
      "widget": "inputs.Button",
      "variant": "Filled",
      "content": "static",
      "command": "click → open-new-run-dialog",
      "board": "Console.html",
      "text": "New run",
      "parent": "header"
    },
    {
      "n": 5,
      "id": "reload",
      "widget": "inputs.Button",
      "variant": "Text",
      "content": "static",
      "command": "click → reload-runs",
      "board": "Console.html",
      "text": "Reload",
      "parent": "header"
    },
    {
      "n": 6,
      "id": "runs-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "fields": "single selection",
      "content": "bound",
      "source": "sftTrainings.title",
      "cardinality": "list",
      "stamps": "run-row",
      "command": "select → select-run(id)",
      "board": "Console.html",
      "columns": [
        "Title",
        "Dataset",
        "Base",
        "State",
        "Baseline → Tuned",
        "Worst class",
        "Misfits open",
        "Filed"
      ],
      "parent": "page"
    },
    {
      "n": 7,
      "id": "run-head",
      "widget": "inputs.Container",
      "variant": "Plain",
      "content": "none",
      "board": "Console.html",
      "parent": "page",
      "layout": {
        "dir": "horizontal",
        "gap": 2
      }
    },
    {
      "n": 8,
      "id": "run-title",
      "widget": "inputs.Label",
      "content": "bound",
      "source": "sftTrainings.title",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 9,
      "id": "chip-dataset",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "content": "bound",
      "source": "sftTrainings.dataset",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 10,
      "id": "chip-base",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "content": "bound",
      "source": "sftTrainings.baseModel",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 11,
      "id": "chip-outdir",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "content": "bound",
      "source": "sftTrainings.outDir",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 12,
      "id": "chip-floor",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "content": "bound",
      "source": "sftTrainings.adoptFloor",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 13,
      "id": "chip-state",
      "widget": "inputs.Chip",
      "variant": "Filled",
      "fields": "tone by owner",
      "content": "bound",
      "source": "sftTrainings.state",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 14,
      "id": "open-ticket",
      "widget": "inputs.Link",
      "content": "bound",
      "source": "sftTrainings.ticketUrl",
      "cardinality": "one",
      "command": "click → open-ticket(id)",
      "board": "Console.html",
      "parent": "run-head"
    },
    {
      "n": 15,
      "id": "stage-tabs",
      "widget": "inputs.Stepper",
      "variant": "Vertical",
      "fields": "click → goto-step(key), never transitions",
      "content": "bound",
      "source": "runSteps.label / .caption / .status",
      "cardinality": "list",
      "stamps": "step-row",
      "command": "click → goto-step(key)",
      "board": "Console.html",
      "parent": "page"
    },
    {
      "n": 16,
      "id": "stage-spec",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 17,
      "id": "spec-grid",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "lakeEnvelope.rows",
      "cardinality": "list",
      "stamps": "spec-row",
      "board": "Console.html",
      "columns": [
        "Family",
        "Stratum",
        "Rows"
      ],
      "parent": "stage-spec"
    },
    {
      "n": 18,
      "id": "spec-note",
      "widget": "inputs.Alert",
      "variant": "Info",
      "content": "static",
      "board": "Console.html",
      "text": "No automation runs before a human accepts this spec.",
      "parent": "stage-spec"
    },
    {
      "n": 19,
      "id": "accept-spec",
      "widget": "inputs.Button",
      "variant": "Filled",
      "content": "static",
      "command": "click → transition(planning)",
      "board": "Console.html",
      "text": "Accept spec",
      "parent": "stage-spec"
    },
    {
      "n": 20,
      "id": "withdraw-spec",
      "widget": "inputs.Button",
      "variant": "Text",
      "content": "static",
      "command": "click → transition(withdrawn)",
      "board": "Console.html",
      "text": "Withdraw",
      "parent": "stage-spec"
    },
    {
      "n": 21,
      "id": "stage-planning",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 22,
      "id": "plan-busy",
      "widget": "inputs.Container",
      "variant": "Plain",
      "fields": "busy only",
      "content": "bound",
      "source": "sftTrainings.stateEnteredAt",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-planning",
      "layout": {
        "dir": "horizontal",
        "gap": 2
      }
    },
    {
      "n": 23,
      "id": "plan-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "planQuotas.stratum",
      "cardinality": "list",
      "stamps": "plan-row",
      "board": "Console.html",
      "columns": [
        "Stratum",
        "Rows",
        "Train quota",
        "Holdout quota"
      ],
      "parent": "stage-planning"
    },
    {
      "n": 24,
      "id": "plan-caps",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "content": "bound",
      "source": "sftTrainings.gpuHoursCap",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-planning"
    },
    {
      "n": 25,
      "id": "stage-generating",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 26,
      "id": "coverage-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "coverage.stratum",
      "cardinality": "list",
      "stamps": "coverage-row",
      "board": "Console.html",
      "columns": [
        "Stratum",
        "Have",
        "Quota",
        "Missing"
      ],
      "parent": "stage-generating"
    },
    {
      "n": 27,
      "id": "generating-note",
      "widget": "inputs.Alert",
      "variant": "Info",
      "content": "static",
      "board": "Console.html",
      "text": "This run generates nothing: coverage comes from the dataset on disk. It parks while any stratum is missing.",
      "parent": "stage-generating"
    },
    {
      "n": 28,
      "id": "stage-holdout",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 29,
      "id": "holdout-split",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "Train, Holdout, Strata covered",
      "content": "bound",
      "source": "sftTrainings.rowsTrain",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-holdout"
    },
    {
      "n": 30,
      "id": "strata-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "holdoutStrata.stratum",
      "cardinality": "list",
      "stamps": "strata-row",
      "board": "Console.html",
      "columns": [
        "Stratum",
        "Train",
        "Holdout",
        "Target"
      ],
      "parent": "stage-holdout"
    },
    {
      "n": 31,
      "id": "strata-floor",
      "widget": "inputs.NumberInput",
      "variant": "Outlined",
      "content": "static",
      "command": "change → filter-strata",
      "board": "Console.html",
      "label": "Floor",
      "parent": "stage-holdout"
    },
    {
      "n": 32,
      "id": "strata-ceiling",
      "widget": "inputs.NumberInput",
      "variant": "Outlined",
      "content": "static",
      "command": "change → filter-strata",
      "board": "Console.html",
      "label": "Ceiling",
      "parent": "stage-holdout"
    },
    {
      "n": 33,
      "id": "guard-contract",
      "widget": "inputs.Container",
      "variant": "Outlined",
      "content": "static",
      "board": "Console.html",
      "text": "Guard contract: no document appears on both sides.",
      "parent": "stage-holdout",
      "part": "contract-box"
    },
    {
      "n": 34,
      "id": "stage-baseline",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 35,
      "id": "baseline-chips",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "micro, macro",
      "content": "bound",
      "source": "sftTrainings.microScore",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-baseline"
    },
    {
      "n": 36,
      "id": "baseline-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "fields": "side = base, worst first",
      "content": "bound",
      "source": "holdoutScores.accuracy",
      "cardinality": "list",
      "stamps": "score-row",
      "board": "Console.html",
      "columns": [
        "Family",
        "Stratum",
        "N",
        "Accuracy"
      ],
      "parent": "stage-baseline"
    },
    {
      "n": 37,
      "id": "baseline-route",
      "widget": "inputs.Label",
      "content": "static",
      "board": "Console.html",
      "text": "If the gap is too wide the run routes back to spec or generating.",
      "parent": "stage-baseline"
    },
    {
      "n": 38,
      "id": "stage-budget",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 39,
      "id": "budget-chips",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "separating, unmatched, weak",
      "content": "bound",
      "source": "sftTrainings.separating",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-budget"
    },
    {
      "n": 40,
      "id": "budget-rule",
      "widget": "inputs.Container",
      "variant": "Outlined",
      "content": "static",
      "board": "Console.html",
      "text": "80 or more separating rows is adequate; fewer than 20 is weak.",
      "parent": "stage-budget",
      "part": "contract-box"
    },
    {
      "n": 41,
      "id": "budget-route",
      "widget": "inputs.Label",
      "content": "bound",
      "source": "sftTrainings.budgetRoute",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-budget"
    },
    {
      "n": 42,
      "id": "stage-training",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 43,
      "id": "job-chips",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "card, job key, epoch, loss, elapsed",
      "content": "bound",
      "source": "sftTrainings.jobKey",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-training"
    },
    {
      "n": 44,
      "id": "train-progress",
      "widget": "inputs.ProgressBar",
      "fields": "step / total steps",
      "content": "bound",
      "source": "sftTrainings.step",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-training"
    },
    {
      "n": 45,
      "id": "pause",
      "widget": "inputs.Button",
      "variant": "Outlined",
      "fields": "hidden unless running",
      "content": "static",
      "command": "click → pause-job(jobKey)",
      "board": "Console.html",
      "text": "Pause",
      "parent": "stage-training"
    },
    {
      "n": 46,
      "id": "resume",
      "widget": "inputs.Button",
      "variant": "Outlined",
      "fields": "hidden unless paused",
      "content": "static",
      "command": "click → resume-job(jobKey)",
      "board": "Console.html",
      "text": "Resume",
      "parent": "stage-training"
    },
    {
      "n": 47,
      "id": "training-queue-link",
      "widget": "inputs.Link",
      "content": "static",
      "command": "click → open-gpu-queue",
      "board": "Console.html",
      "text": "GPU queue",
      "parent": "stage-training"
    },
    {
      "n": 48,
      "id": "training-wait",
      "widget": "inputs.Label",
      "fields": "waiting for the card",
      "content": "bound",
      "source": "sftTrainings.queuePosition",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-training"
    },
    {
      "n": 49,
      "id": "stage-mining",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 50,
      "id": "mining-empty",
      "widget": "inputs.Label",
      "content": "static",
      "board": "Console.html",
      "text": "Not implemented in this pilot; parks with a comment.",
      "parent": "stage-mining"
    },
    {
      "n": 51,
      "id": "stage-misfits",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 52,
      "id": "misfits-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "labels.rows",
      "cardinality": "list",
      "stamps": "misfit-row",
      "board": "Console.html",
      "columns": [
        "Family",
        "Stratum",
        "Rows",
        "Relabelled",
        "Carve-out"
      ],
      "parent": "stage-misfits"
    },
    {
      "n": 53,
      "id": "misfits-rule",
      "widget": "inputs.Container",
      "variant": "Outlined",
      "content": "static",
      "board": "Console.html",
      "text": "Training rows only. prev_label is kept. A human decision outranks the model. Carve-out families go to Labels tickets.",
      "parent": "stage-misfits",
      "part": "contract-box"
    },
    {
      "n": 54,
      "id": "labels-queue-link",
      "widget": "inputs.Link",
      "content": "static",
      "command": "click → open-labels-queue",
      "board": "Console.html",
      "text": "Open Labels queue",
      "parent": "stage-misfits"
    },
    {
      "n": 55,
      "id": "stage-comparing",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 56,
      "id": "compare-chips",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "micro/macro, worst class",
      "content": "bound",
      "source": "sftTrainings.tunedScore",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-comparing"
    },
    {
      "n": 57,
      "id": "compare-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "fields": "both sides",
      "content": "bound",
      "source": "holdoutScores.accuracy",
      "cardinality": "list",
      "stamps": "compare-row",
      "board": "Console.html",
      "columns": [
        "Family",
        "Stratum",
        "N",
        "Base",
        "Tuned",
        "Δ"
      ],
      "parent": "stage-comparing"
    },
    {
      "n": 58,
      "id": "mcnemar-line",
      "widget": "inputs.Label",
      "content": "bound",
      "source": "sftTrainings.mcnemarP",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-comparing"
    },
    {
      "n": 59,
      "id": "weak-alert",
      "widget": "inputs.Alert",
      "variant": "Warning",
      "fields": "shown only when discordant < 20",
      "content": "bound",
      "source": "sftTrainings.discordant",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-comparing"
    },
    {
      "n": 60,
      "id": "stage-adopting",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 61,
      "id": "adopt-table",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "source": "adoptChecks.item",
      "cardinality": "list",
      "stamps": "check-row",
      "board": "Console.html",
      "columns": [
        "Item",
        "Value",
        "OK"
      ],
      "parent": "stage-adopting"
    },
    {
      "n": 62,
      "id": "adopt-fail",
      "widget": "inputs.Alert",
      "variant": "Error",
      "fields": "shown only when guard fails",
      "content": "bound",
      "source": "sftTrainings.worstClass",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-adopting"
    },
    {
      "n": 63,
      "id": "adopt",
      "widget": "inputs.Button",
      "variant": "Filled",
      "fields": "hidden unless guard passes",
      "content": "static",
      "command": "click → transition(done)",
      "board": "Console.html",
      "text": "Adopt",
      "parent": "stage-adopting"
    },
    {
      "n": 64,
      "id": "next-arm",
      "widget": "inputs.Button",
      "variant": "Outlined",
      "content": "static",
      "command": "click → transition(training)",
      "board": "Console.html",
      "text": "Next arm",
      "parent": "stage-adopting"
    },
    {
      "n": 65,
      "id": "withdraw-adopting",
      "widget": "inputs.Button",
      "variant": "Text",
      "content": "static",
      "command": "click → transition(withdrawn)",
      "board": "Console.html",
      "text": "Withdraw",
      "parent": "stage-adopting"
    },
    {
      "n": 66,
      "id": "stage-done",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 67,
      "id": "done-summary",
      "widget": "inputs.Chip",
      "variant": "Outlined",
      "fields": "model dir, scores",
      "content": "bound",
      "source": "sftTrainings.adoptedModelDir",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-done"
    },
    {
      "n": 68,
      "id": "stage-withdrawn",
      "widget": "inputs.Card",
      "variant": "Outlined",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-tabs"
    },
    {
      "n": 69,
      "id": "withdrawn-reason",
      "widget": "inputs.Label",
      "content": "bound",
      "source": "sftTrainings.withdrawnReason",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-withdrawn"
    },
    {
      "n": 70,
      "id": "gpu-strip",
      "widget": "inputs.Container",
      "variant": "Outlined",
      "fields": "always visible",
      "content": "none",
      "board": "Console.html",
      "parent": "page",
      "layout": {
        "dir": "horizontal",
        "gap": 3
      }
    },
    {
      "n": 71,
      "id": "gpu-cards",
      "widget": "inputs.Container",
      "variant": "Plain",
      "fields": "name, skill, utilization bar",
      "content": "bound",
      "source": "gpuCards.name",
      "cardinality": "list",
      "stamps": "gpu-card",
      "board": "Console.html",
      "parent": "gpu-strip",
      "layout": {
        "dir": "horizontal",
        "gap": 3
      }
    },
    {
      "n": 72,
      "id": "gpu-queue",
      "widget": "inputs.Link",
      "content": "static",
      "command": "click → open-gpu-queue",
      "board": "Console.html",
      "text": "GPU queue",
      "parent": "gpu-strip"
    },
    {
      "n": 73,
      "id": "new-run-dialog",
      "widget": "inputs.Dialog",
      "content": "static",
      "board": "NewRun.html",
      "title": "New run",
      "layout": {
        "dir": "vertical",
        "gap": 4
      }
    },
    {
      "n": 74,
      "id": "new-dataset",
      "widget": "inputs.ComboBox",
      "variant": "Outlined",
      "content": "bound",
      "source": "datasetFiles.path",
      "cardinality": "list",
      "board": "NewRun.html",
      "label": "Dataset file",
      "parent": "new-run-dialog",
      "stamps": "option",
      "fields": "label \"Dataset file\""
    },
    {
      "n": 75,
      "id": "new-base",
      "widget": "inputs.TextInput",
      "variant": "Outlined",
      "content": "static",
      "board": "NewRun.html",
      "label": "Base model",
      "parent": "new-run-dialog"
    },
    {
      "n": 76,
      "id": "new-outdir",
      "widget": "inputs.TextInput",
      "variant": "Outlined",
      "content": "static",
      "board": "NewRun.html",
      "label": "Out dir",
      "parent": "new-run-dialog"
    },
    {
      "n": 77,
      "id": "new-floor",
      "widget": "inputs.NumberInput",
      "variant": "Outlined",
      "content": "static",
      "board": "NewRun.html",
      "label": "Adopt floor",
      "parent": "new-run-dialog"
    },
    {
      "n": 78,
      "id": "file-run",
      "widget": "inputs.Button",
      "variant": "Filled",
      "content": "static",
      "command": "click → file-run(spec)",
      "board": "NewRun.html",
      "text": "File run",
      "parent": "new-run-dialog"
    },
    {
      "n": 79,
      "id": "cancel-new",
      "widget": "inputs.Button",
      "variant": "Text",
      "content": "static",
      "command": "click → close-dialog",
      "board": "NewRun.html",
      "text": "Cancel",
      "parent": "new-run-dialog"
    },
    {
      "n": 80,
      "id": "plan-progress",
      "widget": "inputs.ProgressBar",
      "fields": "indeterminate",
      "content": "none",
      "board": "Console.html",
      "parent": "stage-planning"
    },
    {
      "n": 81,
      "id": "train-mix-alert",
      "widget": "inputs.Alert",
      "variant": "Warning",
      "fields": "shown only when gap > 3 points",
      "content": "bound",
      "source": "sftTrainings.trainMixGap",
      "cardinality": "one",
      "board": "Console.html",
      "parent": "stage-holdout"
    }
  ],
  "datasets": [
    {
      "name": "sftTrainings",
      "from": "tickets of kind sftTrainings",
      "fields": [
        {
          "name": "trainMixGap",
          "type": "number"
        },
        {
          "name": "state",
          "type": "enum(spec,planning,generating,holdout,baseline,budget,training,mining,misfits,comparing,adopting,done,withdrawn)"
        },
        {
          "name": "owner",
          "type": "enum(human,computer)"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "runSteps",
      "from": "the 13-state workflow joined with the selected ticket; caption is one live fact",
      "fields": [
        {
          "name": "key",
          "type": "text"
        },
        {
          "name": "label",
          "type": "text"
        },
        {
          "name": "caption",
          "type": "text"
        },
        {
          "name": "status",
          "type": "enum(completed,active,pending)"
        },
        {
          "name": "owner",
          "type": "enum(human,computer,done)"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "holdoutScores",
      "from": "per-stratum eval scores for the run, filtered by run id and side",
      "fields": [
        {
          "name": "runId",
          "type": "uuid"
        },
        {
          "name": "side",
          "type": "enum(base,tuned)"
        },
        {
          "name": "family",
          "type": "text"
        },
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "n",
          "type": "integer"
        },
        {
          "name": "accuracy",
          "type": "number"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "labels",
      "from": "Labels rows with training_set equal to the run's dataset, grouped by family and stratum",
      "fields": [
        {
          "name": "family",
          "type": "text"
        },
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "rows",
          "type": "integer"
        },
        {
          "name": "relabelled",
          "type": "integer"
        },
        {
          "name": "carveOutTicket",
          "type": "text"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "lakeEnvelope",
      "from": "the dataset's lake envelope: families and strata with row counts",
      "fields": [
        {
          "name": "family",
          "type": "text"
        },
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "rows",
          "type": "integer"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "planQuotas",
      "from": "quotas derived by planning (100 train, 30 holdout per stratum)",
      "fields": [
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "rows",
          "type": "integer"
        },
        {
          "name": "trainQuota",
          "type": "integer"
        },
        {
          "name": "holdoutQuota",
          "type": "integer"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "coverage",
      "from": "dataset on disk compared with quotas",
      "fields": [
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "have",
          "type": "integer"
        },
        {
          "name": "quota",
          "type": "integer"
        },
        {
          "name": "missing",
          "type": "integer"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "holdoutStrata",
      "from": "document-partitioned split per stratum",
      "fields": [
        {
          "name": "stratum",
          "type": "text"
        },
        {
          "name": "train",
          "type": "integer"
        },
        {
          "name": "holdout",
          "type": "integer"
        },
        {
          "name": "target",
          "type": "integer"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "adoptChecks",
      "from": "adopt guard evaluated on the ticket",
      "fields": [
        {
          "name": "item",
          "type": "text"
        },
        {
          "name": "value",
          "type": "text"
        },
        {
          "name": "ok",
          "type": "boolean"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "gpuCards",
      "from": "GPU probe",
      "fields": [
        {
          "name": "name",
          "type": "text"
        },
        {
          "name": "skill",
          "type": "text"
        },
        {
          "name": "utilization",
          "type": "number"
        }
      ],
      "cardinality": "list"
    },
    {
      "name": "datasetFiles",
      "from": "lake dataset files available to file a new run against",
      "fields": [
        {
          "name": "path",
          "type": "text"
        }
      ],
      "cardinality": "list"
    }
  ]
}`

func TestTranslateAnatomyTrainingConsole(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(consoleAnatomyJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Rows) != 81 || len(doc.Datasets) != 11 {
		t.Fatalf("anatomy = %d rows, %d datasets; want 81 and 11", len(doc.Rows), len(doc.Datasets))
	}
	stages := 0
	for _, r := range doc.Rows {
		if strings.HasPrefix(r.ID, "stage-") && r.ID != "stage-tabs" {
			stages++
			if r.Parent != "stage-tabs" || r.Widget != "inputs.Card" {
				t.Errorf("%s = %s under %q, want an inputs.Card directly under stage-tabs", r.ID, r.Widget, r.Parent)
			}
		}
	}
	if stages != 13 {
		t.Errorf("stage-<state> cards = %d, want the kind's thirteen states", stages)
	}

	spec, gaps, err := TranslateAnatomy(doc, "Training")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(spec.Pages) != 2 {
		t.Fatalf("pages = %d, want one per board (Console, NewRun)", len(spec.Pages))
	}

	// Everything left for a person is a dropped region of exactly three
	// kinds; nothing is silently lost and nothing is a hard error.
	var wires, fields, columns int
	wire := regexp.MustCompile(`wires are not built`)
	field := regexp.MustCompile(`outside the builder's field vocabulary`)
	column := regexp.MustCompile(`matches no field of entity`)
	for _, g := range gaps {
		if g.Kind != GapDropped {
			t.Errorf("gap %s is %v, want dropped", g.Where, g.Kind)
		}
		switch {
		case wire.MatchString(g.Context):
			wires++
		case field.MatchString(g.Context):
			fields++
		case column.MatchString(g.Context):
			columns++
		default:
			t.Errorf("unclassified gap %s: %s", g.Where, g.Context)
		}
	}
	// Column gaps are raised when the page resolves, where the entity's kind
	// is known (a catalog may make it rpc), so translation reports none.
	if wires != 19 || fields != 39 || columns != 0 {
		t.Errorf("gaps = %d wires, %d prose fields, %d columns; want 19, 39 and 0 at translate (%d total)", wires, fields, columns, len(gaps))
	}

	// The Console board: a Stepper in its Vertical variant carrying the
	// thirteen cards, the run table in its Table variant, and the header.
	_, consoleGaps, console := resolveAndEmit(t, PageSpec{Name: spec.Name, Entities: spec.Entities, Pages: spec.Pages[:1]})
	columns = 0
	for _, g := range consoleGaps {
		if column.MatchString(g.Context) {
			columns++
		}
	}
	if columns != 11 {
		t.Errorf("Console resolve raised %d column gaps, want 11 (the Tree rows whose column titles name no entity field)", columns)
	}
	for _, want := range []string{
		`inputs.NewStepper(`, `"Stepper", "Vertical"`,
		`inputs.NewCard(`, `"Card", "Outlined"`,
		`inputs.NewTree(`, `"Tree", "Table"`,
		`"Training"`, `"New run"`, `"Reload"`,
		`"No automation runs before a human accepts this spec."`,
		`"Accept spec"`, `"Withdraw"`, `"Next arm"`, `"Adopt"`,
		`"Pause"`, `"Resume"`, `"GPU queue"`, `"Open Labels queue"`,
	} {
		if !strings.Contains(console, want) {
			t.Errorf("Console page missing %q", want)
		}
	}
	// The three contract boxes (guard-contract, budget-rule, misfits-rule) are
	// Container rows carrying prose `text`. No widget field takes it, so the
	// builder emits the empty Container and no gap names the lost sentence; the
	// hand-built cards put each sentence in a Label inside the box.
	if got := strings.Count(console, "inputs.NewCard("); got != 13 {
		t.Errorf("Console page builds %d cards, want 13 (one per workflow state)", got)
	}

	// The NewRun board: a dialog whose receiver is the layout container, with
	// the four fields and the two buttons.
	_, newRunGaps, dialog := resolveAndEmit(t, PageSpec{Name: spec.Name, Entities: spec.Entities, Pages: spec.Pages[1:]})
	if len(newRunGaps) != 1 || !strings.Contains(newRunGaps[0].Context, `page root "Dialog" is the receiver widget`) {
		t.Errorf("NewRun resolve gaps = %v, want only the dialog-root note", newRunGaps)
	}
	for _, want := range []string{
		`inputs.NewComboBox(`, `"Dataset file"`, `"Base model"`, `"Out dir"`, `"Adopt floor"`,
		`"File run"`, `"Cancel"`, `inputs.NewNumberInput(`, `inputs.NewTextInput(`,
	} {
		if !strings.Contains(dialog, want) {
			t.Errorf("NewRun page missing %q", want)
		}
	}
	if t.Failed() {
		t.Logf("Console page:\n%s\nNewRun page:\n%s", console, dialog)
	}
}

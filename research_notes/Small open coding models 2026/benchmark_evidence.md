# Small open coding models rival larger/proprietary models — benchmark evidence

## What do the OpenCoder, Yi-Coder, Qwen2.5-Coder, DeepSeek-Coder-V2, StarCoder2, Phi-4, Granite-Code papers claim for 1B-14B models vs GPT-4, CodeLlama-34B, DeepSeek-Coder-33B?

### Takeaway
Across seven 2024 reports, 0.5B–14B open models match or beat 22B–34B open models and approach GPT-4-class scores on HumanEval(+)/MBPP(+)/BigCodeBench/LiveCodeBench, with Qwen2.5-Coder-32B and DeepSeek-Coder-V2-236B explicitly claimed at GPT-4o / GPT-4-Turbo parity.

### Cited Findings
- OpenCoder paper is arXiv:2411.04905, submitted 7 Nov 2024, revised 20 Mar 2025, family 1.5B + 8B base/chat, 2.5T tokens (90% code), fully open weights + data + pipeline — [Source](https://arxiv.org/abs/2411.04905)
- OpenCoder-8B-Instruct: HumanEval 83.5 (HumanEval+ 78.7), MBPP 79.1 (MBPP+ 69.0), BigCodeBench 40.3, BigCodeBench-Hard 16.9, LiveCodeBench 23.2 — [Source](https://huggingface.co/infly/OpenCoder-8B-Instruct)
- OpenCoder-1.5B-Instruct: HumanEval 72.5 (67.7), MBPP 72.7 (61.9), BigCodeBench 33.3, BigCodeBench-Hard 11.5, LiveCodeBench 12.8 — [Source](https://huggingface.co/infly/OpenCoder-8B-Instruct)
- OpenCoder-8B-Base: HumanEval 66.5 (63.4), MBPP 79.9 (70.4), BigCodeBench-Complete Full 40.5, Hard 9.5 — [Source](https://hf.yi-lab.net/infly/OpenCoder-8B-Base)
- OpenCoder-8B-Base HumanEval 83.5 (Instruct) vs StarCoder2-15B 72.6 on same comparison table with 2.5T vs 4.1T tokens — [Source](https://arxiv.org/pdf/2411.04905)
- OpenCoder-8B-Instruct MultiPL-E average 71.0, vs OpenCoder-1.5B 57.5 — [Source](https://huggingface.co/Volko76/OpenCoder-8B-Instruct-GGUF)
- Yi-Coder paper is arXiv:2410.04933 family 1.5B + 9B base/chat, 128K context, Apache 2.0 — [Source](https://github.com/01-ai/Yi-Coder)
- Yi-Coder-9B-Chat: HumanEval 85.4 (HumanEval+ 74.4), MBPP 81.5 (MBPP+ 69.3), reported in HumanEval-Pro study table — [Source](https://arxiv.org/pdf/2412.21199)
- Yi-Coder-9B-Base: HumanEval 53.7 (46.3), MBPP 78.3 (64.6) — [Source](https://arxiv.org/pdf/2412.21199)
- Yi-Coder-9B multilingual base avg beats CodeLlama-34B: Yi 9B avg row 68.1 Python / 70.3 JS vs CodeLlama-34B row 48.2 Python / 42.2 JS / 41.0 avg — [Source](https://github.com/01-ai/Yi-Coder/blob/main/README.md)
- Qwen2.5-Coder Technical Report is arXiv:2409.12186, 19 Sep 2024 (v2 12 Nov 2024), six sizes 0.5B/1.5B/3B/7B/14B/32B, upgrade from CodeQwen1.5 — [Source](https://arxiv.org/pdf/2409.12186)
- Qwen2.5-Coder base Table 5: 0.5B HumanEval 28.0/23.8 MBPP 52.9/47.1 BigCodeBench-Full 40.4 Hard 16.1; 1.3B DeepSeek-Coder baseline 34.8/26.8/55.6/46.9; 1.5B 43.9/36.6/69.2/58.6/59.2/34.6/9.5; StarCoder2-3B 31.7/27.4/60.2/49.1 — [Source](https://arxiv.org/pdf/2409.12186v2)
- Qwen2.5-Coder-3B base 78.7/88.0/87.4/85.7 and 7B base 79.7/88.5/87.6/86.2 on MBPP-3shot style table vs StarCoder2-7B 70.8/86.x and DeepSeek-Coder-6.7B 78.1/87.4 — [Source](https://arxiv.org/pdf/2402.19173)
- Qwen2.5-Coder-0.5B-Instruct: HumanEval 61.6/57.3 MBPP 52.4/43.7 BigCodeBench-Instruct 11.1/1.4 LiveCodeBench 2.0 — [Source](https://cdn.jsdelivr.net/gh/yanfeng98/paper-is-all-you-need/papers/00033-Qwen2.5-Coder.pdf)
- Qwen2.5-Coder-32B base: HumanEval 65.9/60.4 MBPP 83.0/68.2 BigCodeBench 76.4/53.6 — [Source](https://cdn.jsdelivr.net/gh/yanfeng98/paper-is-all-you-need/papers/00033-Qwen2.5-Coder.pdf)
- Qwen2.5-Coder-32B-Instruct flagship: HumanEval 92.7, MBPP 90.2, LiveCodeBench 31.4, Aider 73.7, Spider 85.1, CodeArena 68.9, claimed SOTA open-source matching GPT-4o — [Source](https://qwen2.org/qwen2-5-coder-32b-instruct/ref-alxai_com/)
- Qwen2.5-Coder series claim: powerful/diverse/practical, 32B-Instruct best open-source on EvalPlus/LiveCodeBench/BigCodeBench competitive with GPT-4o; code repair focus — [Source](https://qwenlm.github.io/blog/qwen2.5-coder-family)
- Both Qwen2.5-Coder-7B-Instruct and 14B-Instruct even surpass larger models like CodeStral-22B and DS-Coder-33B (report text truncated after dash) — [Source](https://arxiv.org/pdf/2409.12186v2)
- Qwen2.5 general report is arXiv:2412.15115, 19 Dec 2024: open-weight Qwen2.5-14B-Instruct competitive across benchmarks rivaling GPT-4o-mini; 32B vs GPT-4o — [Source](https://arxiv.org/abs/2412.15115)
- DeepSeek-Coder-V2 paper is arXiv:2406.11931, 17 Jun 2024, MoE 16B (2.4B active) + 236B (21B active), 338 languages (from 86), 128K context (from 16K) — [Source](https://arxiv.org/abs/2406.11931)
- DeepSeek-Coder-V2-236B-Instruct: HumanEval 90.2% (vs GPT-4-Turbo-1106 87.8/0409 88.2, GPT-4o 91.0), MBPP+ 76.2% (vs GPT-4-Turbo 69.3/72.2), LiveCodeBench 43.4, MATH 75.7% (vs GPT-4-Turbo 73.4) — [Source](https://www.alphaxiv.org/abs/2406.11931); [Source](https://github.com/deepseek-ai/deepSeek-Coder-V2)
- DeepSeek-Coder-V2-Lite 16B delivers competitive results despite smaller size, average 65.6% vs 61.9% margin noted in results section — [Source](https://arxiv.org/html/2406.11931?_immersive_translate_auto_translate=1)
- DeepSeek-Coder v1 (base for comparison): 33B-Base beats CodeLlama-34B by 7.9% HumanEval-Python, 9.3% HumanEval-Multilingual, 10.8% MBPP, 5.9% DS-1000; 7B-Base reaches CodeLlama-34B level — [Source](https://deepseekcoder.github.io/)
- StarCoder2 paper is arXiv:2402.19173, 29 Feb 2024, 3B/7B/15B on 3.3–4.3T tokens from Stack v2 (619 languages), GQA + sliding-window 16K — [Source](https://huggingface.co/docs/transformers/v4.46.3/en/model_doc/starcoder2)
- StarCoder2-3B Table 9 greedy: HumanEval 31.7/27.4 MBPP 57.4/47.4, best small model, +60.2% HumanEval+ and +32.4% MBPP+ over StarCoderBase-3B (21.3/17.1/42.6/35.8) — [Source](https://arxiv.org/html/2402.19173v1)
- StarCoder2-15B: HumanEval 72.6, HumanEval+ 63.4, MBPP 75.2, MBPP+ 61.2, DS-1000 62.0, matches/beats CodeLlama-34B at less than half size — [Source](https://www.gen.qa/starcoder2-code-llm-evaluation-explained); [Source](https://huggingface.co/docs/transformers/v4.46.3/en/model_doc/starcoder2)
- Phi-4 Technical Report is arXiv:2412.08905, 12 Dec 2024, 14B, synthetic-data-centric, surpasses teacher GPT-4o on GPQA/MATH — [Source](https://arxiv.org/abs/2412.08905)
- Phi-4 14B simple-evals: MMLU 84.8, GPQA 56.1, MATH 80.4, HumanEval 82.6, beats Qwen2.5-14B-Instruct in 9/12 and beats Llama-3.3-70B-Instruct and Qwen2.5-72B on coding; higher HumanEval/HumanEval+ than any other open-weight incl larger Llamas — [Source](https://www.microsoft.com/en-us/research/wp-content/uploads/2024/12/P4TechReport.pdf); [Source](https://arxiv.org/html/2412.08905)
- Granite Code paper is arXiv:2405.04324, 7 May 2024 (IBM), 3B/8B/20B/34B base+instruct Apache 2.0, enterprise workflows — [Source](https://research.ibm.com/publications/granite-code-models-a-family-of-open-foundation-models-for-code-intelligence)
- Granite-8B-Code (Base/Instruct) consistently outperforms CodeLlama-7B and Mistral-7B / Llama-3-8B on HumanEvalPack / HumanEvalPlus / RepoBench synthesis/fixing/explanation — [Source](https://research.ibm.com/blog/granite-code-models-open-source); [Source](https://arxiv.org/html/2405.04324v1)
- Granite long-context follow-up arXiv:2407.13739 scales 3B/8B from 2K/4K to 128K with no noticeable HumanEval degradation — [Source](https://research.ibm.com/publications/scaling-granite-code-models-to-128k-context)

### Inferences
- The 7B→14B band is the inflection: DeepSeek-Coder-7B ≈ CodeLlama-34B, StarCoder2-15B ≥ CodeLlama-34B, Yi-9B > CodeLlama-34B, Phi-4-14B > Llama-70B on code, Qwen2.5-7B/14B > Codestral-22B.
- EvalPlus (+ variants) systematically shaves 5–14pp off HumanEval/MBPP (e.g. OpenCoder-8B 83.5→78.7, StarCoder2-15B 72.6→63.4), so papers reporting only base HumanEval overstate robustness.
- MoE Lite (DeepSeek-V2 16B/2.4B-active) and dense 8–9B instruct models achieve ~23% LiveCodeBench where 33–34B prior gen sits at 13–22%, marking LiveCodeBench as the cleanest small-beats-large discriminator.

### Gaps
- No unified table with identical decoding (temperature, shots, EvalPlus version) across all seven papers; numbers above mix greedy/base-completion vs instruct/pass@1 and cannot be rank-ordered precisely.
- I could not verify GPT-4 (non-Turbo) head-to-head numbers inside these papers; comparisons are to GPT-4-Turbo/4o/4o-mini, Claude-3-Opus, Gemini-1.5-Pro as listed in DeepSeek-V2 and Phi-4 tables.

## Which peer-reviewed venues (ICLR 2025, NeurIPS 2024, ACL, ICML) or arXiv preprints validate small coding models?

### Takeaway
All seven model reports are arXiv preprints (Feb–Dec 2024); peer-reviewed validation comes indirectly from ACL Findings 2025 (HumanEval-Pro/MBPP-Pro) and the LiveCodeBench/EvalPlus benchmark papers that re-evaluate these exact small models.

### Cited Findings
- OpenCoder arXiv:2411.04905 (cs.CL) v1 7 Nov 2024 v3 20 Mar 2025, no peer-reviewed venue listed — [Source](https://arxiv.org/abs/2411.04905)
- Yi-Coder discussed as arXiv:2410.04933 series via 01-AI blog/README, no venue listed — [Source](https://github.com/01-ai/Yi-Coder)
- Qwen2.5-Coder arXiv:2409.12186 v1 19 Sep 2024 v2 12 Nov 2024 — [Source](https://arxiv.org/pdf/2409.12186v1)
- Qwen2.5 general arXiv:2412.15115 19 Dec 2024 — [Source](https://arxiv.org/abs/2412.15115)
- DeepSeek-Coder-V2 arXiv:2406.11931 17 Jun 2024 cs.SE — [Source](https://arxiv.org/abs/2406.11931)
- StarCoder2 arXiv:2402.19173 29 Feb 2024 cs.SE — [Source](https://arxiv.org/html/2402.19173v1)
- Phi-4 arXiv:2412.08905 12 Dec 2024 cs.CL — [Source](https://arxiv.org/abs/2412.08905)
- Granite Code arXiv:2405.04324 8 May 2024 (v1) plus 2407.13739 18 Jul 2024 long-context — [Source](https://arxiv.org/pdf/2405.04324v1); [Source](https://arxiv.org/html/2407.13739)
- HumanEval-Pro and MBPP-Pro: Evaluating LLMs on Self-Invoking Code Generation is ACL Findings 2025 (long paper 10 Jul 2025, anthology 2025.findings-acl.686) and re-tables Yi-Coder-9B, Qwen2.5-Coder-1.5B/7B/32B, OpenCoder-8B, DeepSeek-Coder-6.7B/33B, CodeLlama — [Source](https://aclanthology.org/2025.findings-acl.686.pdf)
- That ACL paper shows Qwen2.5-Coder-7B base→instruct HumanEval 61.6%→88.4% and documents collapse on Pro variants across all small models — [Source](https://aclanthology.org/2025.findings-acl.686.pdf)
- Think Less, Code Better (ACL-SRW 2026) runs controlled 2x2 on Qwen2.5-Coder-1.5B vs DeepSeek-Coder-1.3B (base+instruct) on HumanEval/MBPP/LiveCodeBench plus 7B/14B validation — [Source](https://aclanthology.org/2026.acl-srw.13/)
- LiveCodeBench paper is arXiv:2403.07974 holistic contamination-free evaluation; compares DeepSeek/CodeLlama/StarCoder2 families and notes HumanEval overfitting split — [Source](https://arxiv.org/html/2403.07974v1)
- EvalPlus (Liu et al. 2023) HumanEval+/MBPP+ is the extension used by OpenCoder/StarCoder2/Qwen2.5-Coder tables — [Source](https://arxiv.org/pdf/2411.04905)
- Current LiveCodeBench leaderboards (75 models, Oct 2026) and HumanEval+ leaderboard (Phi-4-Reasoning 92.9% top) show continued tracking but are aggregator pages with self-reported/unverified flags, not peer review — [Source](https://llm-stats.com/benchmarks/livecodebench); [Source](https://llm-stats.com/benchmarks/humaneval+)

### Inferences
- As of Oct 2026 the evidentiary weight rests on arXiv + ACL Findings re-evaluation, not on ICLR/NeurIPS/ICML acceptances for the model reports themselves.
- ACL 2025/2026 workshops provide the strongest independent check: small instruct models inflate on HumanEval but drop on Pro/LiveCodeBench, tempering vendor claims.

### Gaps
- I found no confirmed ICLR 2025, NeurIPS 2024, or ICML acceptance for OpenCoder/Yi-Coder/Qwen2.5-Coder/DeepSeek-Coder-V2/Phi-4/Granite-Code model reports themselves; venue status should be treated as preprint unless report-writer verifies via ACL Anthology / ICLR proceedings search.
- I found no peer-reviewed SWE-bench-Verified paper result for ≤14B models in this set; SWE-bench evidence below comes from live leaderboards, not papers.

## Which specific under-hyped models beat larger ones (e.g. OpenCoder-8B vs CodeQwen1.5-7B, Yi-Coder-9B vs CodeLlama, Qwen2.5-Coder-14B/32B vs GPT-4o-mini, Phi-4-14B reasoning for code)?

### Takeaway
The clearest small-beats-large wins are Yi-Coder-9B-Chat on LiveCodeBench vs 33–34B models, Qwen2.5-Coder-7B/14B vs Codestral-22B/DeepSeek-33B, OpenCoder-8B vs StarCoder2-15B/CodeQwen1.5-7B, and Phi-4-14B vs 70B Llamas and GPT-4o-mini.

### Cited Findings
- Yi-Coder-9B-Chat LiveCodeBench 23% is the only <10B model over 20%, beating DeepSeekCoder-33B-Instruct 22.3%, CodeGeex4-9B 17.8%, CodeLlama-34B-Instruct 13.3%, CodeQwen1.5-7B-Chat 12% — [Source](https://huggingface.co/01-ai/Yi-Coder-9B)
- Yi-Coder-9B-Chat HumanEval 85.4% described as best-in-class on par with DeepSeek-Coder-33B at fraction of size — [Source](https://hussain-nazary.github.io/top-10-coding-models-under-12b-2026.html)
- Qwen2.5-Coder-7B base HumanEval Pro study: base 61.6% → instruct 88.4%, cited as instruction-tuning example — [Source](https://aclanthology.org/2025.findings-acl.686.pdf)
- Qwen2.5-Coder-32B-Instruct HumanEval 92.7% ranked #5 open-weights on CodeSOTA HumanEval board vs DeepSeek-Coder-V2-Instruct 90.2% open-weights — [Source](https://www.codesota.com/browse/computer-code/code-generation/humaneval)
- Phi-4 14B HumanEval 82.6% vs Qwen2.5-14B-Instruct 72.1%, GPT-4o-mini 86.2%/78.9% variant, Llama-3.3-70B 80.4% on same simple-evals table — [Source](https://www.microsoft.com/en-us/research/wp-content/uploads/2024/12/P4TechReport.pdf)
- Phi-4-Reasoning 14B HumanEval+ 92.9% leads 10-model HumanEval+ leaderboard; Granite-3.3-8B-Base 86.1% tied third — [Source](https://llm-stats.com/benchmarks/humaneval+)
- Granite-3.3-8B Base/Instruct HumanEval 89.7% each on 66-model HumanEval aggregator (self-reported/unverified flag noted on page) — [Source](https://llm-stats.com/benchmarks/humaneval)
- Granite-4.1-8B claimed HumanEval 87.2 EvalPlus 80.2 competitive with 3–4x larger Qwen (secondary comparison page, treat as vendor-adjacent) — [Source](https://www.aimadetools.com/blog/granite-4-1-vs-qwen-3-6-27b)
- DeepSeek-Coder-V2-Lite 16B average 65.6% vs 61.9% noted as competitive despite smaller size in multilingual HumanEval/MBPP+ section — [Source](https://arxiv.org/html/2406.11931?_immersive_translate_auto_translate=1)
- StarCoder2-3B beats DeepSeekCoder-1.3B (28.7/23.8/55.4/46.9) and StableCode-3B (28.7/24.4/53.1/43.1) on all four HumanEval/MBPP/EvalPlus splits — [Source](https://arxiv.org/html/2402.19173v1)
- SWE-bench-Verified / LiveCodeBench live coding board Sep 2026: frontier proprietary 80–95%, Qwen2.5-32B row 51.20, Qwen3-Coder-Flash 51.60, Devstral-Small 53.60/46.80 — small open cluster far below frontier on agentic repair despite generation parity — [Source](https://www.datalearner.com/en/leaderboards/category/code?benchmark=SWE-bench%20Verified&licenseType=open&modelSize=34b&modelType=chatLLM)
- Phi-4-mini 3.8B HumanEval 74.4% cited as best coding-per-GB in Q4 2.5GB file (secondary aggregator, single source) — [Source](https://hussain-nazary.github.io/top-10-coding-models-under-12b-2026.html)

### Inferences
- Under-hyped winners by benchmark type: generation (HumanEval/MBPP) → Qwen2.5-Coder-7B/14B and Phi-4-14B; contamination-resistant (LiveCodeBench) → Yi-9B and OpenCoder-8B; multilingual → Yi-9B and Granite-8B; reasoning-augmented → Phi-4-Reasoning.
- SWE-bench-Verified remains the exception: ≤32B open models sit ~50–54% vs 80–95% frontier, so small-beats-large does not extend to agentic repair without scaffolding.

### Gaps
- I found no primary-source SWE-bench-Lite table inside the seven papers for a 1B–14B model beating a 33B+ model; live boards suggest parity fails there.
- Granite-3.3/4.1 87–89% HumanEval figures appear only on aggregator/secondary pages with unverified flags; need IBM primary table before citing as peer-grade evidence.
- BigCodeBench-Hard and MultiPL-E numbers for Phi-4 and Granite were sparse in fetched sources; report-writer should pull full Tables 1–2 from arXiv PDFs if cross-model Hard comparison is needed.

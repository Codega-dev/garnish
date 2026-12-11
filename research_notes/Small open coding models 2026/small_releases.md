# Small open coding models 2026 (<=16GB fit)

## Which Qwen2.5-Coder, Qwen3, Qwen3-Coder, Yi-Coder, DeepSeek-Coder-V2-Lite, StarCoder2, OpenCoder, CodeGemma, Granite-Code, Phi-4-mini/Phi-4, Llama-3.2, Mistral Devstral Small, SmolLM2, Olmo-3 variants fit in 16GB (FP16 vs Q4/Q8 size)?

### Takeaway
Dense models <=14-15B fit in 16GB at Q4 (7-8B also at Q8, 0.5-4B even at FP16); 24B dense only at Q4 (~15GB); 30B-A3B MoE is borderline/over 16GB at Q4 and needs Q3 or partial offload.

### Cited Findings
- Qwen2.5-Coder series includes six sizes 0.5B/1.5B/3B/7B/14B/32B, each in Base and Instruct — [Source](https://qwenlm.github.io/blog/qwen2.5-coder-family/)
- Qwen2.5-Coder context is 32K for 0.5B/1.5B/3B and 128K (131,072) for 7B/14B/32B — [Source](https://qwenlm.github.io/blog/qwen2.5-coder-family/)
- Qwen2.5-Coder 0.5B=0.49B/24 layers, 1.5B=1.54B/28 layers, 3B=3.09B/36 layers, 7B=7.61B/28 layers, 14B=14.7B/48 layers, 32B=32.5B/64 layers — [Source](https://qwenlm.github.io/blog/qwen2.5-coder-family/)
- Qwen2.5-Coder 0.5B/1.5B/7B/14B/32B are Apache 2.0, 3B is Qwen-Research (non-commercial research/evaluation only) — [Source](https://qwenlm.github.io/blog/qwen2.5-coder-family/); checkpoint-level license table confirms same split — [Source](https://openweightlicenses.com/family/qwen2-5-coder)
- Qwen2.5-Coder release 12 Nov 2024, trained on 5.5T tokens, 32B matched GPT-4o on coding at release — [Source](https://ai-tldr.dev/models/qwen2-5-coder/)
- Qwen3 released 28-29 Apr 2025 with 6 dense (0.6B/1.7B/4B/8B/14B/32B) + 2 MoE (30B-A3B, 235B-A22B), all Apache 2.0 — [Source](https://qwenlm.github.io/blog/qwen3/)
- Qwen3 official context table: 32K for 0.6B/1.7B/4B, 128K for 8B/14B/32B — [Source](https://qwenlm.github.io/blog/qwen3/); secondary summary claims 128K for 4B+ — [Source](https://lablab.ai/tech/qwen/qwen3); conflict noted, prefer official blog table
- Qwen3 trained on ~36T tokens, 119 languages, unified thinking/non-thinking mode with thinking budget — [Source](https://arxiv.org/html/2505.09388v1)
- Qwen3-4B released 2025-04-28 under Apache 2.0 — [Source](https://openlaboratory.ai/models/qwen3-4b)
- Qwen3-Coder-30B-A3B-Instruct is MoE: 30.5B total / 3B active, 48 layers, 128 experts / 8 activated — [Source](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct); also listed as 30B total/3B active MoE under Apache 2.0 — [Source](https://theopenweights.com/news/qwen3-coder-30b-a3b-lsuz)
- Qwen3-Coder announced July 2025 as most agentic code model, 256K natively / 1M with extrapolation — [Source](https://qwenlm.github.io/blog/qwen3-coder/); model launch date Jul 31 2025, context 256K, max output 16K — [Source](https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-qwen-qwen3-coder-30b-a3b-instruct.html); 262,144-token context also reported — [Source](https://theopenweights.com/news/qwen3-coder-30b-a3b-lsuz)
- Qwen3-Coder-30B-A3B-Instruct LICENSE file is Apache 2.0 — [Source](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct/blob/main/LICENSE)
- Yi-Coder series (01.AI) released 2024-09-05 in 1.5B and 9B, Base + Chat, 128K max context, 52 languages, continued-pretrained on 2.4T tokens — [Source](https://github.com/01-ai/Yi-Coder/blob/main/README.md); HF cards confirm 128K table — [Source](https://huggingface.co/01-ai/Yi-Coder-1.5B)
- Yi-Coder weights + code under Apache 2.0 — [Source](https://github.com/01-ai/Yi-Coder/blob/main/README.md); Ollama yi-coder:9b license blob is Apache 2.0 text — [Source](https://ollama.com/library/yi-coder:9b/blobs/43070e2d4e53)
- StarCoder2 family is 3B/7B/15B, GQA, 16,384 context with 4,096 sliding window, FIM-trained, 3.3-4.3T tokens from The Stack v2 — [Source](https://huggingface.co/docs/transformers/en/model_doc/starcoder2)
- StarCoder2-3B trained by ServiceNow / 7B by Hugging Face / 15B by NVIDIA; 3B matches StarCoder1-15B, 15B matches 33B+ models on evals — [Source](https://huggingface.co/blog/starcoder2)
- StarCoder2 license is BigCode OpenRAIL-M v1 (royalty-free but use-restricted, not OSI-open) — [Source](https://huggingface.co/blog/starcoder2); Transformers doc confirms OpenRAIL — [Source](https://huggingface.co/docs/transformers/en/model_doc/starcoder2)
- OpenCoder (INF/M-A-P) is 1.5B + 8B Base/Instruct, pretrained 2.5T tokens (90% code), SFT 4.5M examples — [Source](https://github.com/OpenCoder-llm/OpenCoder-llm)
- OpenCoder sequence length 4K (1.5B) / 8K (8B); arch table: 1.5B 24 layers/2240 hidden, 8B 32 layers/4096 hidden (Llama-3.1-8B-like), vocab 96,640 — [Source](https://arxiv.org/html/2411.04905v1); model table confirms 4K/8K — [Source](https://huggingface.co/infly/OpenCoder-1.5B-Instruct)
- OpenCoder license is custom INF permissive license (perpetual/global/royalty-free but revocable, PRC/Shanghai jurisdiction), allows commercial use — [Source](https://huggingface.co/infly/OpenCoder-1.5B-Instruct/blob/main/LICENSE); HF card states commercial applications allowed — [Source](https://huggingface.co/infly/OpenCoder-8B-Instruct)
- CodeGemma (Google) is 2B PT + 7B PT/IT, decoder-only, +500-1000B tokens over Gemma, FIM-capable — [Source](https://ai.google.dev/gemma/docs/codegemma/model_card); 8K context same as Gemma — [Source](https://huggingface.co/blog/codegemma)
- CodeGemma license is Gemma Terms (gated, `license: gemma`), not Apache/MIT — [Source](https://huggingface.co/lmstudio-community/codegemma-7b-GGUF/raw/main/README.md)
- Granite Code (IBM) is 3B/8B/20B/34B Base+Instruct, Apache 2.0 for research+commercial, trained on 116 languages — [Source](https://github.com/ibm-granite/granite-code-models/blob/main/README.md); paper confirms 3-34B range and Apache 2.0 — [Source](https://arxiv.org/html/2405.04324)
- Granite Code base contexts: 3B 2048 / 8B 4096 / 20B 8192 / 34B 8192 — [Source](https://arxiv.org/html/2405.04324); long-context 3B/8B extension to 128K released under Apache 2.0 — [Source](https://arxiv.org/html/2407.13739)
- SmolLM2 (Hugging Face) is 135M/360M/1.7B, Apache 2.0, 8K context (extended 2K→8K via RoPE 130K), 1.7B trained ~11T tokens — [Source](https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B); discussion confirms config.json 8192 — [Source](https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B/discussions/1); 16K instruct variant exists via RoPE 500K finetune — [Source](https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B-Instruct-16k)
- Devstral Small 2 (Mistral, 24B dense) released Dec 9 2025, 256K context, Apache 2.0, FP8 weights ~25.8GB — [Source](https://mistral.ai/news/devstral-2-vibe-cli/); weight size 25.8GB FP8 — [Source](https://www.osbbd.com/open-models/devstral-small-2)
- Ollama devstral-small-2 is 15GB with 384K advertised context — [Source](https://ollama.com/library/devstral-small-2); Unsloth GGUF notes 24B runs on single RTX 4090 / 32GB Mac, 256K window — [Source](https://huggingface.co/api/resolve-cache/models/unsloth/Devstral-Small-2-24B-Instruct-2512-GGUF/9504386b7f4bee6fdade80244b4b523cfa219312/README.md?download=true&etag=%222a10f485a3f6af60ba9ca49bbf3471b315d654b4%22)

### Inferences
- VRAM fit (weights only, add ~1-3GB KV/cache at long context): FP16 ≈ params×2B; Q8 ≈ params×1B; Q4 ≈ params×0.5-0.6B. Hence: <=4B fits FP16 (<9GB); 7-8B fits Q8 (~8GB) and Q4 (~4-5GB) but not FP16 (~15-17GB); 9B fits Q8 (~9-10GB)/Q4 (~5-6GB); 14-15B fits Q4 (~8-9GB) not FP16 (~29-31GB); 24B fits only Q4 (~13-15GB, matches Ollama 15GB tag); 30B-A3B MoE stores all 30.5B experts so Q4 ≈ 17-19GB — over 16GB without Q3/IQ3 or CPU offload despite only 3B active per token.
- Qwen3-4B/8B/14B + Qwen2.5-Coder-7B/14B + Yi-Coder-1.5B/9B + StarCoder2-3B/7B + OpenCoder-1.5B/8B + Granite-3B/8B + SmolLM2-1.7B + CodeGemma-2B/7B are the safe 16GB-quant picks; StarCoder2-15B only at Q4/Q5; Qwen3-Coder-30B-A3B and Devstral-Small-2-24B require Q4 and short context Discipline.
- Qwen2.5-Coder-3B is the licensing trap in an otherwise Apache-2.0 family (Qwen-Research non-commercial).

### Gaps
- No reliable source fetched for DeepSeek-Coder-V2-Lite (16B MoE, 2.4B active), Phi-4-mini/Phi-4 (MIT, 128K), Llama-3.2-1B/3B (Llama Community, 128K), DeepSeek-R1-Distill-Qwen-7B/14B, Olmo-3, Granite-4.0, Devstral Small v1 (May 2025) — search backend 429s; sizes/context/licenses/quant tables for these need a follow-up pass.
- Exact GGUF byte sizes for Qwen3/Qwen2.5-Coder Q4/Q8 (Ollama/LM Studio tables) not fetched; estimates above use params×bpp rule, not vendor tables.

## What 2025-2026 releases are less advertised but open-weight (e.g. Qwen3-4B/8B/14B, Qwen3-Coder-30B-A3B quantized, Devstral-2, Granite 4.0, DeepSeek-R1-Distill-Qwen-7B/14B, OpenCoder-8B, StarCoder2-7B/15B)?

### Takeaway
The 2025 coding-capable sweet spot is Qwen3-4B/8B/14B, Qwen3-Coder-30B-A3B (quantized), Devstral Small 2-24B (Q4), and SmolLM2-1.7B-16K; OpenCoder-8B and StarCoder2 remain niche because of short context / RAIL license.

### Cited Findings
- Qwen3 family (Apr 2025) includes small dense 0.6B/1.7B/4B usable on-device plus 8B/14B generalists, all Apache 2.0 — [Source](https://qwenlm.github.io/blog/qwen3/)
- Qwen3-2507 refresh (Jul-Aug 2025) added Instruct/Thinking-2507 in 4B and 30B-A3B with up to 1M-token handling — [Source](https://github.com/QwenLM/Qwen3?tab=readme-ov-file)
- Qwen3-Coder-30B-A3B (Jul 2025) gives 256K-1M agentic coding with 3B active compute — [Source](https://qwenlm.github.io/blog/qwen3-coder/); AWS lists launch Jul 31 2025 — [Source](https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-qwen-qwen3-coder-30b-a3b-instruct.html)
- Devstral 2 family (Dec 9 2025): Devstral 2-123B Modified-MIT (revenue-gated) + Devstral Small 2-24B Apache 2.0, both 256K, multimodal input — [Source](https://mistral.ai/news/devstral-2-vibe-cli/); Small 2 scores ~68% on SWE-style benchmark per press — [Source](https://arstechnica.com/ai/2025/12/mistral-bets-big-on-vibe-coding-with-new-autonomous-software-engineering-agent/)
- SmolLM2-1.7B-Instruct-16K (Feb 2025) extends base 8K to 16K via SmolTalk/LongAlign/SeaLong finetune — [Source](https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B-Instruct-16k)
- OpenCoder intermediate pretrain checkpoints (1.5B/8B) released Nov 2024 plus data-cleaning pipeline Dec 2024 — [Source](https://github.com/OpenCoder-llm/OpenCoder-llm)
- Granite long-context 3B/8B-128K and GGUF Q4 variants (3B/8B/20B/34B instruct) exist for local run — [Source](https://arxiv.org/html/2407.13739); IBM GGUF list — [Source](https://www.ibm.com/granite/docs/how-to/quantization/code/)
- Qwen2.5-Coder superseded by Qwen3-Coder (Jul 2025) as flagship but weights remain downloadable/used — [Source](https://ai-tldr.dev/models/qwen2-5-coder/)

### Inferences
- Less-advertised but valuable for 16GB code rigs: Qwen3-4B-Instruct-2507 (tiny, long-context), Qwen3-8B/14B (128K generalist-coders), Qwen3-Coder-30B-A3B-GGUF Q4/Q3 (agentic, needs quant), Devstral-Small-2-24B-Q4 (15GB Ollama tag, 256K), SmolLM2-1.7B-16K (edge autocompletion).
- Granite-4.0, DeepSeek-R1-Distill-Qwen-7B/14B, Olmo-3 not verifiable in this pass — treat any fit claims as unconfirmed.

### Gaps
- Granite 4.0 (2025), DeepSeek-R1-Distill-Qwen-7B/14B (Jan 2025), Olmo-3 variants, Devstral Small v1 vs Small 2 delta, Qwen3-Coder-Flash / Qwen3-Next coding relevance: no primary source fetched.
- No benchmark-per-VRAM comparison (HumanEval/MultiPL-E/SWE-bench vs Q4 degradation) collected; would need Ollama/LM Studio size tables + leaderboard fetch.

## What are exact Hugging Face ids and open licenses (Apache 2.0, MIT, etc)?

### Takeaway
Most families are Apache 2.0; exceptions are Qwen2.5-Coder-3B (Qwen-Research), StarCoder2 (OpenRAIL-M), CodeGemma (Gemma Terms), OpenCoder (custom INF license).

### Cited Findings
- Qwen2.5-Coder HF org `Qwen/Qwen2.5-Coder-{0.5B,1.5B,3B,7B,14B,32B}` (+`-Instruct`); HF 7B card shows 7.61B/131,072 context — [Source](https://huggingface.co/Qwen/Qwen2.5-Coder-7B); license split Apache except 3B Qwen-Research — [Source](https://openweightlicenses.com/family/qwen2-5-coder)
- Qwen3 HF org `Qwen/Qwen3-{0.6B,1.7B,4B,8B,14B,32B,30B-A3B,235B-A22B}`; GitHub confirms naming — [Source](https://github.com/QwenLM/Qwen3?tab=readme-ov-file); all Apache 2.0 — [Source](https://qwenlm.github.io/blog/qwen3/)
- Qwen3-Coder HF id `Qwen/Qwen3-Coder-30B-A3B-Instruct` (Apache 2.0 LICENSE blob) — [Source](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct/blob/main/LICENSE); model page confirms MoE spec — [Source](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct)
- Yi-Coder HF ids `01-ai/Yi-Coder-1.5B`, `01-ai/Yi-Coder-9B` (+`-Chat`); Apache 2.0 — [Source](https://huggingface.co/01-ai/Yi-Coder-1.5B); model table — [Source](https://huggingface.co/01-ai/Yi-Coder-9B)
- StarCoder2 HF ids `bigcode/starcoder2-3b`, `bigcode/starcoder2-7b`, `bigcode/starcoder2-15b`; BigCode OpenRAIL-M v1 — [Source](https://huggingface.co/bigcode)
- OpenCoder HF ids `infly/OpenCoder-1.5B-Base`, `infly/OpenCoder-1.5B-Instruct`, `infly/OpenCoder-8B-Base`, `infly/OpenCoder-8B-Instruct`; custom INF license — [Source](https://huggingface.co/infly/OpenCoder-1.5B-Instruct); code repo MIT but weights under INF terms — [Source](https://github.com/OpenCoder-llm/OpenCoder-llm)
- CodeGemma HF ids `google/codegemma-2b`, `google/codegemma-7b`, `google/codegemma-7b-it`; Gemma Terms (`license: gemma`) — [Source](https://huggingface.co/lmstudio-community/codegemma-7b-GGUF/raw/main/README.md); model card — [Source](https://huggingface.co/google/codegemma-7b)
- Granite HF org `ibm-granite/granite-{3b,8b,20b,34b}-code-{base,instruct}(-8k)`; Apache 2.0 — [Source](https://github.com/ibm-granite/granite-code-models/blob/main/README.md)
- SmolLM2 HF ids `HuggingFaceTB/SmolLM2-135M`, `HuggingFaceTB/SmolLM2-360M`, `HuggingFaceTB/SmolLM2-1.7B` (+`-Instruct`, `-Instruct-16k`); Apache 2.0 — [Source](https://huggingface.co/HuggingFaceTB/SmolLM2-1.7B)
- Devstral Small 2: Mistral announcement (Apache 2.0) — [Source](https://mistral.ai/news/devstral-2-vibe-cli/); GGUF mirror `unsloth/Devstral-Small-2-24B-Instruct-2512-GGUF` (Apache 2.0) — [Source](https://huggingface.co/api/resolve-cache/models/unsloth/Devstral-Small-2-24B-Instruct-2512-GGUF/9504386b7f4bee6fdade80244b4b523cfa219312/README.md?download=true&etag=%222a10f485a3f6af60ba9ca49bbf3471b315d654b4%22)

### Inferences
- Canonical 16GB-safe HF picks with permissive licenses: `Qwen/Qwen2.5-Coder-7B-Instruct`, `Qwen/Qwen2.5-Coder-14B-Instruct`, `Qwen/Qwen3-4B`, `Qwen/Qwen3-8B`, `Qwen/Qwen3-14B`, `01-ai/Yi-Coder-9B-Chat`, `infly/OpenCoder-8B-Instruct` (custom license caveat), `ibm-granite/granite-8b-code-instruct`, `HuggingFaceTB/SmolLM2-1.7B-Instruct`.
- Use-restricted ids (`bigcode/starcoder2-*`, `google/codegemma-*`) need legal review before commercial embedding despite being downloadable.

### Gaps
- Exact HF ids/licenses for DeepSeek-Coder-V2-Lite (`deepseek-ai/DeepSeek-Coder-V2-Lite-*`), DeepSeek-R1-Distill-Qwen-7B/14B, Phi-4-mini (`microsoft/Phi-4-mini-instruct`), Llama-3.2 (`meta-llama/Llama-3.2-1B/3B`), Olmo-3, Granite-4.0, Devstral Small v1 (`mistralai/Devstral-Small-24B-*`) not verified this pass — do not cite without a fetch.

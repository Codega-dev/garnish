# Visibility Shift: Why 16GB-Friendly Open Models Feel Rarer in 2025-2026

## Did releases stop or just shift to small dense + small-MoE? Timeline 2024-2026

### Takeaway
Releases did not stop — they shifted from single 7B flagships to a barbell of tiny dense (0.6B-4B) plus capable 24B-32B dense and 30B-A3B sparse MoE, while headlines chased 100B-480B frontier MoE, creating a hype-shift not a halt.

### Cited Findings
- Meta released Llama-3.2 1B and 3B (plus 11B/90B vision) on September 25, 2024, as lightweight text models for edge/mobile with 128K context and distillation from Llama-3.1 8B/70B — [Meta](https://ai.meta.com/blog/llama-3-2-connect-2024-vision-edge-mobile-devices); license card confirms Version Release Date: September 25, 2024 — [Hugging Face](https://huggingface.co/meta-llama/Llama-3.2-1B)
- DeepSeek open-sourced DeepSeek-R1-Zero, R1 and six dense distills from R1 based on Llama and Qwen — [Hugging Face R1](https://huggingface.co/deepseek-ai/DeepSeek-R1); distills are 1.5B/7B/14B/32B from Qwen-2.5 series plus 8B from Llama-3.1-8B and 70B from Llama-3.3-70B — [GitHub](https://github.com/deepseek-ai/DeepSeek-R1)
- DeepSeek-R1-Distill-Qwen-1.5B commit message is Release DeepSeek-R1 committed Jan 20, 2025 — [Hugging Face commit](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Qwen-1.5B/commit/80da49efd7aed5a338dfa7f23f75a9311f0dec20); paper DeepSeek-R1 published Jan 22, 2025 — [Hugging Face](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Llama-8B)
- Mistral Small 3 released Jan 30, 2025, followed by Mistral Small 3.1 on Mar 17, 2025 (24B dense, 128K, Apache 2.0, multimodal) — [AIReleaseTracker](https://aireleasetracker.com/company/mistral); Small 3.1 announced as best in weight class with 150 tok/s — [Mistral](https://mistral.ai/news/mistral-small-3-1?id=MistralSmall3.1); model card dates March 17, 2025 — [Mistral Docs](https://docs.mistral.ai/models/model-cards/mistral-small-3-1-25-03)
- Qwen3 family released April 28-29, 2025: 6 dense (0.6B, 1.7B, 4B, 8B, 14B, 32B) + 2 MoE (30B-A3B, 235B-A22B), hybrid thinking/non-thinking — [TechCrunch](http://techcrunch.com/2025/04/28/alibaba-unveils-qwen-3-a-family-of-hybrid-ai-reasoning-models); official post confirms same lineup — [Qwen](https://qwenlm.github.io/blog/qwen3); Qwen3-4B can rival Qwen2.5-72B-Instruct, Qwen3-30B-A3B outcompetes QwQ-32B — [Qwen](https://qwenlm.github.io/blog/qwen3)
- Devstral Small (24B agentic coding, Mistral + All Hands AI) released May 21, 2025 under Apache 2.0 — [Mistral](https://mistral.ai/news/devstral); Devstral Small 1.1 followed July 2025 — [Vendr](https://www.vendr.com/marketplace/mistral-ai)
- SmolLM3 released July 8, 2025 as small, multilingual, long-context (128K) reasoner with full recipe — [Hugging Face Blog](https://huggingface.co/blog/smollm3)
- Qwen3-Coder flagship 480B-A35B-Instruct released July 22, 2025 with 256K native / 1M extrapolated context — [Qwen](https://qwenlm.github.io/blog/qwen3-coder); guide confirms July 22, 2025 — [Qwen3-Coder Guide](https://www.qwen3coder.com/); family also includes 30B-A3B-Instruct and Qwen3-Coder-Next small hybrid for local dev — [GitHub](https://github.com/QwenLM/Qwen3-Coder)
- Qwen3-Next-80B-A3B (sparse MoE, 80B total / 3B active) released Sept 10, 2025, matching dense 32B at <10% training cost — [Qwen](https://qwen.ai/blog?id=qwen3-next)
- IBM Granite-4.0 released Oct 2, 2025 including Granite-4.0-H-Micro (3B hybrid Mamba-2) and Granite-4.0-Micro (3B dense), Apache 2.0, with larger sizes planned by end-2025 — [IBM](https://www.ibm.com/new/announcements/ibm-granite-4-0-hyper-efficient-high-performance-hybrid-models); framed as bet on small over scale — [IBM Think](https://www.ibm.com/think/news/granite-4-bets-big-on-small-models?lnk=thinkhpsp1us); Ollama lists granite4:3b at 3.4B Q4_K_M 2.1GB — [Ollama](https://ollama.com/library/granite4:3b)
- Olmo 3 family released Nov 20, 2025: dense 7B and 32B with Base/Instruct/Think variants, fully open with Dolma 3 data — [Grant tracker](https://www.open-source-ai.tech/grants/olmo-3-molmo-2-release-line); Olmo 3 32B called best fully-open at release, Think 32B flagship for reasoning — [Interconnects](https://www.interconnects.ai/p/olmo-3-americas-truly-open-reasoning); paper arXiv:2512.13961 submitted Dec 15, 2025 — [arXiv](https://arxiv.org/abs/2512.13961)
- Devstral 2 (123B dense) + Devstral Small 2 (24B) released Dec 9, 2025 with 256K context, Small 2 Apache 2.0 / 2 modified MIT — [Mistral](https://mistral.ai/news/devstral-2-vibe-cli); specs confirmed — [TechCrunch](https://techcrunch.com/2025/12/09/mistral-ai-surfs-vibe-coding-tailwinds-with-new-coding-models); docs date Dec 9, 2025 — [Mistral Docs Small 2](https://docs.mistral.ai/models/model-cards/devstral-small-2-25-12)
- Qwen2.5-Coder series spans 0.5B/1.5B/3B/7B/14B/32B code-specific models — [Ollama](https://ollama.com/search?q=qwen); technical report lists 1.5B through 32B-Instruct — [arXiv HTML](https://arxiv.org/html/2409.12186v3)

### Inferences
- The perception of scarcity is driven by announcement hierarchy: every vendor leads with its largest MoE (235B-A22B, 480B-A35B, 123B) even when the same release contains 0.6B-14B artifacts that ship quietly to Hugging Face/Ollama.
- Coding-specific small coverage actually widened: Qwen2.5-Coder (2024) → Devstral Small 24B (May 2025) → Qwen3 4B/8B/14B + 30B-A3B (Apr 2025) → Qwen3-Coder-30B-A3B + Next (mid-2025) → Devstral Small 2 24B (Dec 2025) gives continuous 16GB-relevant coding options.
- Fully-open lineage (Olmo 3, SmolLM3, Granite 4.0) is the exception that proves the rule: permissive + data-open releases get less press than same-size Apache-2.0-only weights.

### Gaps
- No reliable primary-source date found for Qwen2.5-Coder initial release (Sept vs Nov 2024 claims conflict); needs Qwen blog archive check.
- Ministral 3 3B/8B/14B Dec 2025 and Mistral Small 4 / Medium 3.5 lineage mentioned only in secondary trackers; primary Mistral changelog not verified.
- Qwen3-Coder-30B-A3B exact ship date not isolated from July 22 flagship announcement; Qwen GitHub lists it without separate date.

## How does quantization keep 24B-32B usable in 16GB, masking small-model marketing?

### Takeaway
Q4_K_M GGUF (≈0.6 bytes/param) shrinks 24B-34B from ~48-68GB FP16 to ~14-20GB on disk, so with partial offload, small contexts, and unified memory the same “too big” checkpoint runs on 16GB-class machines — reducing pressure to market a separate small dense.

### Cited Findings
- Qwen2.5-32B-Instruct GGUF Q4_K_M file is 19.85GB vs 65.54GB F16 (−69.7%), VRAM ~21GB vs ~66GB — [pbhappliedsystems](https://huggingface.co/pbhappliedsystems/qwen-2.5-32B-instruct-gguf-Q4-K-M)
- Qwen3-32B Q4_K_M file is 19.8GB — [Hugging Face](https://huggingface.co/Antigma/Qwen3-32B-GGUF/blob/main/qwen3-32b-q4_k_m.gguf); generic table: 34B needs ~68GB FP16 / ~36GB Q8 / ~22GB Q4_K_M / ~16GB Q3_K_S; Q4_K_M is recommended default — [PromptQuorum 2026](https://www.promptquorum.com/local-llms/llm-quantization-explained)
- Mistral-Small-3.1-24B-Instruct GGUF Q4_K_M/L explicitly described as optimized to run on GPUs with as low as 16GB VRAM — [Ollama community](https://ollama.com/LoTUs5494/mistral-small-3.1:Q4_K_M); Devstral Small 2 24B is 14.33GB at Q4_K_M needing ~18GB with 16K context, fitting 24GB card — [LocalAIMaster](https://localaimaster.com/models/devstral)
- Qwen3.6-27B Q4_K_M is 16.82GB file, ~18.9GB memory at 4K context — exceeds 16GB Apple M4 usable 10.5GB without offload tricks — [localmodel.run](https://localmodel.run/model/qwen3.6-27b); 27B-class Q4 weights alone (~17.8GB) plus 5-7GB KV at 64K needs 32GB — [Ollama community](https://ollama.com/oamazonasgabriel/qwen3.8-27b:q4-km-32gbGPU)
- Community rule of thumb: pick a quant 1-2GB smaller than total VRAM (or VRAM+RAM for max quality with offload); K-quants (QX_K_X like Q5_K_M, Q4_K_M) are default recommendation over I-quants — [bartowski](https://huggingface.co/bartowski/DeepSeek-R1-Distill-Llama-8B-GGUF); same guidance on 14B/7B pages — [bartowski 14B](https://huggingface.co/bartowski/Qwen2.5-14B-Instruct-GGUF)
- Ollama serves llama3.2:3b as 2.0GB Q4_K_M — [Ollama](https://ollama.com/library/llama3.2:3b); granite4:3b as 2.1GB Q4_K_M — [Ollama](https://ollama.com/library/granite4:3b)

### Inferences
- Quantization collapses the marketing distinction between “16GB model” (≤14B FP16 or ≤24B Q4) and “24GB model” (24B-32B Q4): the same 24B weight file is sold as 16GB-viable (short context + CPU offload) or 24GB-optimal (full offload + 16K+ KV) depending on vendor framing.
- For coding agents with large KV (32K-256K contexts advertised on Qwen3, Devstral, Mistral Small), VRAM math breaks: weights fit but KV does not, pushing users to smaller dense (4B/8B/14B) or 30B-A3B MoE with fewer active params — a nuance rarely in launch posts.
- AWQ/GPTQ/MLX were not quantified here, but GGUF Q4_K_M dominance in Ollama/LM Studio/llama.cpp distribution explains why Hugging Face originals (F16) look “too big” while one-click installs feel small.

### Gaps
- No citable AWQ vs GPTQ vs MLX vs GGUF quality/size tradeoff numbers collected; Unsloth Dynamic GGUF Q8_K_XL claim of near-lossless not verified.
- No controlled HumanEval/LiveCodeBench delta for Q4_K_M vs F16 on 24B-32B coders found; pbhappliedsystems page claims no significant change but full intervals not fetched.
- 16GB viability with realistic coding context (e.g., 32K-128K KV) vs advertised 4K idle numbers remains unmodeled.

## Where to track new small coding releases that are less advertised?

### Takeaway
No single feed covers small coders; reliable discovery stacks Ollama library + LM Studio catalog for runnable artifacts, Hugging Face collections/papers for primaries, and Artificial Analysis + LiveCodeBench/BigCode + Epoch for signal on quality.

### Cited Findings
- Ollama library exposes runnable tags by size: qwen3 with 0.6b/1.7b/4b/8b/14b/30b/32b/235b (41.5M pulls) — [Ollama qwen3](https://ollama.com/library/qwen3); qwen2.5-coder with 0.5b/1.5b/3b/7b/14b/32b (22.9M) — [Ollama search](https://ollama.com/search?q=qwen); llama3.2:3b Q4_K_M 2.0GB — [Ollama](https://ollama.com/library/llama3.2:3b); devstral-small-2:24b 2.3M pulls — [Ollama](https://ollama.com/library/devstral-small-2:24b); mistral-small3.1 vision support noted May 15, 2025 — [Ollama Blog](https://ollama.com/blog/multimodal-models)
- LM Studio model pages give memory requirements directly (Olmo 3: min 6GB, max 19GB) plus size/tokens/layers table (7B 5.93T tokens, 32 layers) — [LM Studio](https://lmstudio.ai/models/olmo3)
- Hugging Face hosts primaries: DeepSeek-R1 collection (10 items) — [Hugging Face](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Llama-8B); Qwen3 collection — linked from launch — [TechCrunch](http://techcrunch.com/2025/04/28/alibaba-unveils-qwen-3-a-family-of-hybrid-ai-reasoning-models); SmolLM3 blog with recipe — [Hugging Face Blog](https://huggingface.co/blog/smollm3); Granite-4.0-language-models GitHub linked from Ollama — [Ollama](https://ollama.com/library/granite4:3b)
- Artificial Analysis maintains open-weights filters and size buckets: Medium (40B-150B), Small (4B-40B), Tiny (≤4B) — [Artificial Analysis](https://artificialanalysis.ai/models/open-source/medium); Tiny page tracks Qwen3.5 0.8B etc. — [Artificial Analysis](https://artificialanalysis.ai/models/open-source/tiny); Intelligence Index v4.3.2 aggregates 10 evals incl. LiveCodeBench — [Methodology](https://artificialanalysis.ai/methodology/intelligence-benchmarking)
- LiveCodeBench official leaderboard ranks by Pass@1 over dated contest windows (e.g., 454 problems 8/1/2024-5/1/2025) — [LiveCodeBench](https://livecodebench.github.io/leaderboard.html); evals.report mirrors with open-weights filter, top open BigCodeBench DeepSeek V3 40.5% Dec 26, 2024 — [evals.report BigCodeBench](https://evals.report/benchmarks/bigcodebench?tab=scores); Qwen3-Coder-480B 58.5% LiveCodeBench Jul 22, 2025 — [evals.report LiveCodeBench](https://evals.report/benchmarks/livecodebench)
- Epoch AI tracks models with benchmark pages (e.g., Devstral Small 2 Dec 9, 2025) — [Epoch](https://epoch.ai/models/devstral-small-2)
- arXiv is primary for technical reports: Qwen3 report May 14-15, 2025 — [arXiv](https://arxiv.org/abs/2505.09388?utm_source=chatgpt.com); Olmo 3 report Dec 15, 2025 — [arXiv](https://arxiv.org/abs/2512.13961); Devstral paper Sept 2025 — [arXiv PDF](https://arxiv.org/pdf/2509.25193)

### Inferences
- Practitioner workflow that catches quiet small releases: watch Hugging Face org pages (Qwen, Mistral, AllenAI, IBM-granite) + Ollama library “new” + LM Studio catalog, then cross-check Artificial Analysis small/tiny boards and LiveCodeBench for whether the small checkpoint is actually coding-competent.
- Vendor blogs (Qwen, Mistral, IBM, Ai2) remain the only timely source for license + size + context; aggregators lag by days-weeks and sometimes mislabel MoE total vs active params.
- Papers with Code / CodeSOTA coverage for code is thin (e.g., CodeSOTA LiveCodeBench page lists single model) — do not rely on it alone for small-coder discovery.

### Gaps
- Hugging Face trending page and Papers with Code code-generation leaderboard not fetched; coverage claim unverified.
- LM Studio and Ollama release logs/changelogs (versioned announcement history) not systematically surveyed — only individual model pages cited.
- Epoch AI small-model systematic coverage (e.g., does Epoch benchmark ≤15B?) not confirmed; only one model page found.
- arXiv cs.SE vs cs.CL split for coding-model discovery not evaluated.

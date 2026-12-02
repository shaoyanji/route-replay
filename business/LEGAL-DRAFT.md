# Legal Outline: Terms of Service & Privacy Policy

> **IMPORTANT NOTICE:** This document is a **structural outline prepared for review by qualified legal counsel**. It is **not legal advice** and must not be published as binding Terms of Service or a Privacy Policy without drafting and review by an attorney licensed in the company's operating jurisdiction(s).

---

## Part 1: Terms of Service — Key Provisions to Draft

### 1. Scope: Open-Source Software vs. Hosted Service
- Distinguish clearly between:
  - The open-source `route-replay` CLI and Go library (`pkg/routereplay`), governed solely by the **MIT License** (`LICENSE`).
  - The hosted platform (private dataset storage, managed fork-replay runners, GitHub Action control plane, public leaderboard, and signed scorecards), governed by the Terms of Service and, for Enterprise, a Master Services Agreement (MSA).

### 2. Submitted Source Code & Strategy Adapters
- **Customer IP ownership:** Submitting a router adapter, container image, or Go package to a private hosted run does **not** transfer ownership of the customer's routing logic or trade secrets. The company receives only a limited, revocable, non-exclusive license to compile, execute, and log outputs strictly to perform the requested replay runs.
- **Public leaderboard submissions:** Clarify that code submitted via public GitHub PRs to the open leaderboard repository is licensed under the repository's contribution license (e.g., MIT / Apache-2.0) and is publicly visible.
- **Sandboxing & acceptable use:** Prohibit submitting malicious code, cryptominers, network-scanning payloads, sandbox escape attempts, or non-deterministic adapters designed to exfiltrate private datasets or game timing/RPC infrastructure. Reserve the right to terminate runs and suspend accounts for abuse.
- **Confidentiality of private strategies:** For Team/Enterprise hosted runs, specify isolation boundaries (ephemeral containers, no cross-tenant disk/memory sharing, no inspection of proprietary binaries by staff except with written support consent). For customers with strict alpha-protection requirements, point to the Enterprise self-hosted VPC runner option.

### 3. Dataset Licensing & Provenance
- **Public on-chain datasets curated by `route-replay`:**
  - Specify the license under which curated datasets are distributed (e.g., CC BY 4.0 or CC0 for derived public-chain intent tables, with attribution to dataset hash/version).
  - Verify upstream data-provider terms (e.g., RPC providers, Dune, subgraphs, or indexers) allow redistribution of extracted historical swap intents in commercial and public datasets.
- **Customer-uploaded private datasets:**
  - Customer represents and warrants it has the right to upload the dataset (including any off-chain/RFQ intent records) and that it does not contain prohibited personal data or third-party proprietary data uploaded in breach of contract.
  - Grant `route-replay` a narrow license to store, validate, and replay the dataset exclusively for that customer—explicitly prohibiting `route-replay` from using a customer's private intents to train models, build public datasets, or benchmark competitors without explicit written opt-in.

### 4. Published Scores, Leaderboard & Dispute Resolution
- **Methodology transparency & versioning:** Every published score is tied to a specific harness version, dataset hash, and printed formula. Reserve the right to update the scoring formula or saturation bounds in new major/minor versions while keeping historical editions immutable.
- **Defamation / trade-libel risk mitigation:**
  - State clearly that published scores are **reproducible, objective computational outputs** of a disclosed formula applied to a disclosed dataset—not subjective endorsements, investment ratings, or allegations of fault.
  - Provide a documented **errata and dispute process** (e.g., 14-day review window for verifiable harness bugs, RPC/endpoint anomalies, or stale data, with dated additive errata notes rather than silent retroactive edits).
  - If `route-replay` ever scores third-party public routers that did *not* opt in, counsel should review nominative fair use of trademarks/logos and commercial disparagement risk. Requiring opt-in submissions (or clearly labeling unendorsed reference adapters) reduces this risk significantly.
- **No financial, trading, or regulatory compliance advice:**
  - Disclaim that scorecards are informational engineering tools. Even if an Enterprise customer uses signed scorecards as supporting evidence for EU MiCA Article 78 best-execution record-keeping, the customer remains solely responsible for its regulatory compliance and legal obligations.

### 5. Limitation of Liability & Indemnification
- Standard SaaS warranty disclaimer ("as-is"), exclusion of consequential damages (explicitly including **trading losses, on-chain reverts, gas burn, lost MEV/surplus, or slashing penalties** if a router performs worse in production than in replay), and liability cap tied to fees paid in the prior 12 months.
- Customer indemnification for third-party claims arising from customer-uploaded datasets or unauthorized router code.

---

## Part 2: Privacy Policy — Key Provisions to Draft

### 1. Categories of Data Processed
- **Account & billing data:** Name, work email, GitHub/SSO identity, organization membership, billing address, payment metadata (processed via Stripe; no raw card storage).
- **Operational telemetry:** CI run metadata (timestamps, exit codes, dataset hashes, compute duration, RPC CU consumed), IP addresses, and security audit logs.
- **Blockchain / intent data:** Dataset JSON files contain a `trader` field (e.g., `0x...` EVM wallet address) alongside token addresses, amounts, and timestamps (`schema/dataset.schema.json`).
  - *Question for counsel:* Under EU GDPR and UK GDPR, pseudonymous public wallet addresses may be treated as personal data when linkable to an individual. Counsel should advise on lawful basis (legitimate interest vs. contract performance) and whether private customer datasets require a **Data Processing Addendum (DPA)** where the customer is Controller and `route-replay` is Processor.

### 2. Data Retention & Deletion
Define explicit default retention schedules by tier and artifact type:

| Artifact | Free | Team | Enterprise | Deletion Mechanism |
| --- | --- | --- | --- | --- |
| Public leaderboard scorecards & PRs | Indefinite (public git history) | Indefinite (public) | Indefinite (public) | Errata/withdrawal notice; git history immutable |
| Private uploaded datasets | N/A | Until customer deletes or 30 days post-termination | Custom per MSA (e.g., 30 days post-termination) | Hard delete from S3 + cryptographic key destruction |
| Private scorecards & per-intent logs | N/A | 12 months rolling | 36+ months per MSA | Automated lifecycle expiry + on-demand API delete |
| Ephemeral runner containers & build caches | Destroyed immediately post-run | Destroyed immediately post-run | Destroyed immediately post-run (or customer VPC) | Automated container teardown |
| Billing & audit records | N/A | 7 years (tax/accounting) | 7 years (tax/accounting) | Statutory retention |

### 3. Subprocessors & International Transfers
- Maintain a public subprocessor list (e.g., AWS for compute/S3, Alchemy/QuickNode for archive RPC, GitHub for Actions/auth, Stripe for billing) with advance notice of changes for Enterprise DPA customers.
- Include Standard Contractual Clauses (SCCs) / UK IDTA if serving EU/UK CASPs or routing teams.

### 4. Security & Breach Notification
- Encryption in transit (TLS 1.3) and at rest (AES-256 / KMS for private datasets and scorecards).
- Commit to a concrete security-incident notification window (e.g., within 72 hours of confirming unauthorized access to private datasets or customer code, aligned with GDPR Article 33).

---

## Open Questions for Legal Counsel Before Launch

1. **Entity & jurisdiction:** Should the operating entity be a US Delaware C-Corp or an EU entity if MiCA best-execution audit packs become a primary Enterprise wedge?
2. **Unsolicited third-party benchmarking:** What is the legal boundary for publishing reference scores of open-source or public-API routers that have not explicitly opted into the leaderboard?
3. **Wallet addresses in datasets:** Should `route-replay` hash or strip the `trader` field by default in curated public datasets to minimize GDPR exposure without affecting routing determinism?
4. **Export controls / sanctions screening:** Does hosting replay runs for DeFi/crypto teams require OFAC/sanctions screening on Enterprise contracts or wallet addresses appearing in historical datasets?

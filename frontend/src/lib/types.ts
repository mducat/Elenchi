// Hand-written mirror of api/openapi.yaml (subset used by the UI).
// Regenerate full types with `npm run gen:api` (openapi-typescript) when the contract changes.

import type { Theme } from './themes';

export type UUID = string;
export type StatementKind = 'FACT' | 'NORM' | 'DEF' | 'QUAL' | 'MODAL';
export type ReviewStatus = 'PROPOSED' | 'VALIDATED' | 'REJECTED' | 'RETRACTED';
export type ConflictKind = 'REBUT' | 'UNDERCUT' | 'UNDERMINE';
export type Semantics = 'GROUNDED' | 'PREFERRED' | 'STABLE';

export interface ApiError { code: string; message: string; /** When several things are sent together, which one is refused. */ item?: number }

export interface Debate {
	id: UUID; title: string; question: string; kind: 'INQUIRY' | 'DELIBERATION';
	language: string; visibility: 'PUBLIC' | 'PRIVATE'; created_by: UUID; created_at: string;
	group_id?: UUID; group_name?: string; my_group_role?: GroupRole;
	/** Nothing changes in it from then on, until somebody reopens it. */
	concluded_at?: string; themes: Theme[];
	/** Moderation keeps it out of the lists, and nothing changes in it. */
	archived_at?: string; can_set_aside: boolean;
	/** What the reader may do in it; `can_set`: change its settings. */
	can_conclude: boolean; can_reopen: boolean; can_choose_themes: boolean; can_reword: boolean; can_set: boolean;
	settings: DebateSettings;
	/** The debate that this one is a sub-question of. */
	parent?: DebateRef;
}

/** RUNNERS: whoever opened the debate, the reviewers and the moderators of its group. */
export type WhoMay = 'RUNNERS' | 'ANYONE';
export const LLM_GAPS = ['ANSWER', 'REASON', 'OBJECTION', 'REPLY', 'QUESTION', 'MEANING', 'IMPLICATION'] as const;
/** MODELS: only language models write; PEOPLE: they do not see the debate. */
export const PARTICIPANTS = ['BOTH', 'PEOPLE', 'MODELS'] as const;
export type Participants = (typeof PARTICIPANTS)[number];
/** The rules that change from one debate to another… */
export interface DebateSettings {
	participants: Participants;
	/** It is at its first step: only what bears on its concepts can be argued. */
	defining: boolean;
	conclude: WhoMay; reopen: WhoMay; themes: WhoMay;
	/** Of its question. */
	reword: WhoMay;
	repeats: 'RULES' | 'TWO' | 'ONE'; llm_gaps: (typeof LLM_GAPS)[number][];
	/** Among models only: how many of the real cases that they cite are looked up online, at most. */
	fact_checks: number;
	/** Among models only: where things stand is looked up online before the first turn. */
	starting_facts: boolean;
	/** Between camps of models: they put the question in figures, when it can be. */
	calculation: boolean;
}
/** How the question of a debate was worded, oldest first, and what is proposed for it or for an answer. */
export interface DebateWordings {
	question: { number: number; text: string; reason?: string; author?: string; model?: string; since: string; arguments: number; objections: number }[];
	proposals: WordingProposal[];
	/** The answers that the reader may reword. */
	answers: UUID[];
}
/** `model`: its moderator proposes it, rather than a person. */
export interface WordingProposal {
	id: UUID; answer?: ClaimRef; text: string; reason?: string; author?: string; model?: string; can_adopt: boolean; can_dismiss: boolean; created_at: string;
}
/** …and those that change from one person to another. */
export interface UserSettings {
	accept_own: boolean; reviewed_oppositions: boolean; show_named: boolean; llm_proposals: boolean;
	tell_conclusions: boolean; tell_repeats: boolean;
	list_order: 'DEVELOPED' | 'WRITTEN'; list_length: 8 | 20 | 50;
}

/** What the rules read in a text, and the public debate closest to it. */
export interface AnalysisPreview {
	claims: { start: number; end: number; text: string }[]; // offsets in code points
	links: { kind: 'support' | 'objection'; from: number[]; to: number; cue: string }[];
	debate?: { id: UUID; title: string };
	matches: { claim: number; statement_id: UUID; text: string; verdict: 'same' | 'refines' | 'opposite' | 'quantity' }[];
}

export type GroupRole = 'OWNER' | 'MODERATOR' | 'MEMBER';
export interface Group {
	id: UUID; name: string; description: string; created_at: string; member_count: number; debate_count: number;
	my_role?: GroupRole; invite_code?: string;
}
export interface GroupMember { user_id: UUID; handle: string; role: GroupRole; joined_at: string }
export interface GroupDetail { group: Group; members: GroupMember[]; debates: Debate[] }

export interface ClaimReviewImportResult { statement_id: UUID; source_id: UUID; role: 'SUPPORTS' | 'CONTESTS' | 'CONTEXT'; rating: string; created: boolean }

export interface ExtractionKindMetrics { kind: string; accepted: number; edited: number; rejected: number; pending: number }
export interface QueueMetrics {
	kind: string; queued: number; running: number; failed: number; dead: number; succeeded_24h: number;
	oldest_queued_seconds: number; p50_seconds: number; p95_seconds: number;
}
export interface PlatformMetrics {
	generated_at: string;
	extraction: { reviewed: number; accepted: number; edited: number; rejected: number; pending: number; acceptance_rate: number; correction_rate: number; by_kind: ExtractionKindMetrics[] };
	queue: QueueMetrics[]; live: { subscribers: number; debates_followed: number };
}

export interface Contribution {
	id: UUID; debate_id: UUID; author_id: UUID; author_handle?: string; text: string; language: string;
	extraction_consent: boolean; extraction_job_id?: UUID; created_at: string; redacted: boolean; reply_to?: RepliedTo;
	/** By its author; what it said before is in its versions. */
	edited_at?: string; withdrawn_at?: string;
	/** What its author chose to show, and what they showed when they wrote it if it was another. */
	author_side?: ShownSide; author_side_then?: ShownSide;
}
export type Stance = 'FOR' | 'AGAINST' | 'UNDECIDED';
/** `answer`: in the words that they chose. */
export interface ShownSide { stance: Stance; answer?: ClaimRef; since: string }
export interface SideChoice { stance: Stance; statement_id?: UUID }
/** `reworded`: what the answer says now. `gone`: it is no longer in the debate, and nobody sees the side. */
export interface MySide { side?: ShownSide; reworded?: string; gone?: boolean }
/** What a post said, and since when. */
export interface ContributionVersion { text: string; language: string; since: string }
export interface ClaimRef { id: UUID; text: string }
/** A claim somebody accepts. `former`: what it said then, if it says something else now. `scheme`: as in a premise that has its own. */
export interface AcceptedClaim { id: UUID; canonical_id: UUID; text: string; former?: string; withdrawn: boolean; scheme?: string }
export interface AcceptedArgument {
	id: UUID; scheme: string; review_status: ReviewStatus; premises: AcceptedClaim[]; conclusion: AcceptedClaim; accepted_at: string;
}
/** `claims`: those accepted on their own, even when an accepted argument has them too. */
export interface AcceptedInDebate { debate: DebateRef; arguments: AcceptedArgument[]; claims: AcceptedClaim[] }
/** An objection of the debate between two things that somebody accepts. `argument_id`: only its reasoning for `against` is contested. */
export interface Opposition { conflict_ids: UUID[]; claim: ClaimRef; against: ClaimRef; argument_id?: UUID; pending: boolean; reconciled: boolean }
/** Starting points that go together. `added`, `missing`: what changed since it was named. */
export interface CoherentGroup { claims: UUID[]; named?: { id: UUID; name: string; shown: boolean; added: ClaimRef[]; missing: ClaimRef[] } }
/** What somebody accepts in a debate, as a whole. `former_sets`: names whose claims are in no group any more. `others`: how many groups other people show there. */
export interface Position {
	starting_points: ClaimRef[]; oppositions: Opposition[]; groups: CoherentGroup[]; complete: boolean; others: number;
	former_sets: { id: UUID; debate_id: UUID; name: string; shown: boolean; claims: ClaimRef[] }[];
}
/** `accepted`: by the reader too. `against`: what they accept that an objection opposes to it. */
export interface ShownClaim { id: UUID; text: string; accepted: boolean; against: ClaimRef[] }
/** A group that somebody shows in a debate. */
export interface ShownSet { id: UUID; name: string; author_handle: string; own: boolean; claims: ShownClaim[] }
/** What a post answers. */
export interface RepliedTo { contribution_id?: UUID; author_handle?: string; text?: string; claim?: ClaimRef }

export interface FeedAnswer { question_id: UUID; prompt: string; conclusion_id: UUID; conclusion: string }
/** `claims`: published from the post. `pending`: for its author, how many still await their decision. */
export interface FeedItem {
	contribution: Contribution; signals: string[]; occurrence_count: number; answers?: FeedAnswer[]; claims?: ClaimRef[]; pending?: number;
}
export interface Feed { mode: string; items: FeedItem[]; open_questions?: CriticalQuestion[]; next_cursor?: string }

export interface ContributionAccepted { contribution_id: UUID; job_id?: UUID; status: 'PROCESSING' | 'STORED'; accepted_at: string }

export interface Job {
	id: UUID; kind: string; status: 'QUEUED' | 'RUNNING' | 'SUCCEEDED' | 'FAILED' | 'DEAD';
	attempts: number; max_attempts: number; last_error?: string; result?: Record<string, unknown>;
}

export interface Suggestion {
	id: UUID; contribution_id: UUID; job_id: UUID;
	kind: 'SPAN' | 'INFERENCE' | 'CRITICAL_QUESTION' | 'RELATION' | 'DUPLICATE';
	ref: string; payload: Record<string, any>; confidence?: number; provenance: Record<string, any>;
	status: 'PENDING' | 'ACCEPTED' | 'EDITED' | 'REJECTED' | 'DEFERRED'; result_id?: UUID; review_note?: string;
}

export type Side = 'FOR' | 'AGAINST';
/** What the author of a post keeps of its breakdown. Ends of links are refs of claims, or ids of claims of the debate. */
export interface BreakdownReview {
	/** `apart`: a claim of its own, not other words for the one it was read as. */
	claims: { ref: string; text?: string; kind?: StatementKind; statement_id?: UUID; apart?: boolean }[];
	links: { side: Side; from: string[]; to: string; scheme?: string }[];
	/** Links that the post makes already, to withdraw. */
	unlinks?: UUID[];
	/** The one that read what is decided on. */
	job_id?: UUID;
}
export interface BreakdownResult { claims: Record<string, UUID>; inferences: UUID[]; conflicts: UUID[] }

export interface Statement {
	id: UUID; canonical_id: UUID; text: string; kind: StatementKind; language: string;
	granularity: string; scope: Record<string, unknown>; structured: Record<string, unknown>;
	status: string; version: number; revision_reason?: string; created_by?: UUID; created_at: string;
	supersedes?: UUID; superseded: boolean;
}

/** Of a publication found from its DOI. `issued`: 2021, 2021-03 or 2021-03-09. */
export type SourceCitation = { doi?: string; authors?: string[]; issued?: string } & Record<string, unknown>;
export interface SourceCreate {
	source_type: string; hierarchy_level?: number; title: string; publisher?: string; uri?: string;
	published_at?: string; retrieved_at?: string; citation?: SourceCitation;
}
export interface SourceFound { source: SourceCreate; retracted: boolean }
export interface Source {
	id: UUID; source_type: string; hierarchy_level?: number; title: string; publisher?: string; uri?: string;
	published_at?: string; retrieved_at?: string; citation: SourceCitation; correction_status: string;
}
export interface SourceLink { statement_id: UUID; role: string; locator: Record<string, unknown>; independence_group?: string; /** The group that it stays in. */ only_group?: string; source: Source }
export interface Occurrence { id: UUID; contribution_id: UUID; statement_id: UUID; start: number; end: number; quote: string }
export interface StatementRelation { id: UUID; kind: 'DUPLICATE_OF' | 'REFINES'; from_id: UUID; to_id: UUID; review_status: ReviewStatus }
export interface DeductionSource { id: UUID; text: string; disputed: boolean }
export interface Deduction {
	key: string; text: string; kind: 'FACT' | 'NORM'; strength: 'SURE' | 'LIKELY'; steps: string[];
	from: DeductionSource[]; proposals: DeductionSource[]; against: DeductionSource[];
}
/** What a language model proposes for a gap of the debate (see /llm/guide). */
export interface LlmProposal {
	id: UUID; kind: (typeof LLM_GAPS)[number]; claim?: { id: UUID; text: string }; question?: string;
	/** What is defined. */
	concept?: string;
	text: string; in_debate: boolean; note?: string; model: string; by?: string; created_at: string;
}
export const STARTING_KINDS = ['SCALE', 'POLICY', 'TRIED', 'COST', 'DISPUTED', 'POSITION'] as const;
/** What agents know before they debate. `caveat`: what limits it. `side`: FOR, AGAINST or a camp. A person otherwise. */
export interface StartingFact {
	id: UUID; kind: (typeof STARTING_KINDS)[number]; text: string; caveat?: string; url: string; source: string;
	disputes: { side?: string; by?: string; text: string }[];
}
export const FACT_VERDICTS = ['CONTRADICTED', 'PARTLY', 'CONFIRMED', 'NOT_FOUND'] as const;
/** What a page says of something that a claim holds to have happened. `said`: the claim then, if it was worded again since. */
export interface FactCheck {
	id: UUID; claim: ClaimRef; said?: string; turn: number; fact: string; verdict: (typeof FACT_VERDICTS)[number]; finding: string; url?: string; source?: string;
	/** `side`: FOR, AGAINST or a camp. A person otherwise. */
	answers: { side?: string; by?: string; accepts: boolean; text: string }[]; created_at: string;
}
/** One look at a page that a fact comes from, by the server or by a person. `missing`: the figures that it gives no more. */
export interface PageReading {
	id: UUID; outcome: 'SAME' | 'THERE' | 'MISSING' | 'UNVERIFIABLE' | 'UPDATED' | 'CONTRADICTED' | 'RETRACTED'; trouble?: 'GONE' | 'SILENT' | 'UNREADABLE' | 'NOT_FOUND';
	missing: string[]; value?: string; passage?: string; finding?: string; url: string; source?: string; by_person: boolean; by?: string; read_at: string;
}
/** A fact found online that a debate rests on, and what became of its page. `change`: what is new; `to_review`: nobody decided since. */
export interface PageWatch {
	id: UUID; kind: 'STARTING_FACT' | 'CHECK' | 'PREDICTION'; text: string; found?: string; url: string; source?: string; reading: boolean; readings: PageReading[];
	change?: PageReading; to_review: boolean; claims: { id: UUID; text: string; why: 'CHECKED' | 'FIGURES' | 'AGENT' | 'PERSON' }[]; sentences: string[];
	due?: { on: string; why: string; past: boolean }; rulings: { id: UUID; holds: boolean; note?: string; by?: string; at: string }[];
}
export interface PageWatches { facts: PageWatch[]; may_read: boolean; may_find: boolean; followed_by?: string }
/** Agents that debate in turn, run by scripts/agents.py: for and against an answer, or several camps. */
export type LlmRole = 'FOR' | 'AGAINST' | 'MODERATOR' | 'CAMP';
export interface Exchange {
	/** `private`: nothing is looked up online. */
	private: boolean;
	id: UUID; debate_id: UUID; model: string; by?: string; answer?: { id: UUID; text: string };
	max_turns: number; turns: { number: number; role: LlmRole; camp?: string; person: boolean; written: number; note?: string; not_opened?: string; directions: string[]; asks: { to: string; claim?: ClaimRef; text: string }[]; granted: (ClaimRef & { said?: string })[]; created_at: string }[];
	next?: { number: number; role: LlmRole; camp?: string; phase: 'DEFINE' | 'ARGUE'; last: boolean; closing: boolean; person: boolean };
	/** The sides that people hold instead of an agent. No `side`: they have yet to choose a camp. */
	seats: { side?: string; by?: string }[]; can_defend: boolean;
	/** Where it runs, for whoever started it. `can_run`: they can have their connector run it. */
	can_run?: boolean; run?: { state: 'ASKED' | 'RUNNING' | 'WAITING' | 'HALTED'; connector: string; open: boolean; reason?: string };
	between_camps: boolean; can_join?: boolean; more_turns?: number;
	/** Those that did not join are proposed by the moderator. `text`: the answer that a camp defends. */
	camps: { number: number; name: string; answer?: ClaimRef; text: string; why?: string; joined: boolean; after_turn: number; reopens: boolean }[];
	/** What sets the camps apart. `stances`: every one that they took, in order. `claims`: what was said on it, as whoever wrote it said; none in the first debates. */
	issues: { id: UUID; text: string; turn: number; stances: { camp: string; turn: number; holds: boolean; reason?: string; /** What it would do or say on it, as one sentence. */ proposes?: string }[]; claims: UUID[];
		/** Of one that the exchange goes into: what kind of disagreement it is, the same point as a short question, and of a WORD the one with several senses. */
		kind?: 'FACT' | 'WORD' | 'FUTURE' | 'VALUE'; question?: string; word?: string;
		/** Why it does not go into it. */
		left_out?: string;
		/** Of a FACT: what was found online. */
		verdict?: (typeof FACT_VERDICTS)[number]; finding?: string; url?: string; source?: string;
		/** What it came to in the summary. `missing`: what one would have to know to go further. */
		outcome?: 'SETTLED' | 'NARROWED' | 'OPEN' | 'CHOICE'; outcome_text?: string; missing?: string }[];
	/** What would change the mind of each camp, said at its first turn. `issue`: the one on which it turns. */
	cruxes: { camp: string; turn: number; shown: string; then: string; issue?: UUID }[];
	/** The real cases that were looked up online. `can_contest`: the reader may say that one is wrong. */
	checks: FactCheck[]; can_contest: boolean;
	/** Where things stood before the debate, looked up online: a sub-question has those of the larger debate. No `situation_missing`: it was not looked up. */
	situation: StartingFact[]; situation_missing?: string[]; may_situate?: boolean;
	/** What its agents do now about the calculation of the debate, before the next turn; without a camp, the one that takes no side. `not_calculated`: why it wrote none. */
	calculation_step?: { step: 'SHARED' | 'SOURCE' | 'VERSION' | 'CRITIQUE' | 'REPLY' | 'UPDATE' | 'READING'; camp?: string }; calculated?: boolean; not_calculated?: string;
	/** The turn of the summary that was brought up to date with the sub-questions: the sides speak after it, then the moderator. */
	updates_after?: number;
	/** The sub-question that the moderator opened, which it waits for. `led`: it is the exchange of such a one, and runs with the main debate. */
	opens_questions?: boolean; aside?: { debate_id: UUID; question: string; turns: number; max_turns: number }; led?: boolean;
	end_reason?: 'DONE' | 'LIMIT' | 'STOPPED'; can_stop: boolean; created_at: string; ended_at?: string;
}
/** What a person needs to speak for the side they hold. `side` and `by`: FOR, AGAINST or the name of a camp. */
export interface PersonTurn {
	number: number; side: string; answer?: ClaimRef; asks: { to: string; claim?: ClaimRef; text: string }[];
	objections: { id: UUID; claim: ClaimRef; by: string; thesis: ClaimRef; concept?: string; objection_type?: ObjectionType }[];
	/** `worn`: it was answered enough, and can only be granted. */
	others: { claim: ClaimRef; by: string; concept?: string; reply?: ClaimRef; worn: boolean }[];
	mine: ClaimRef[];
	/** Said by this side, contradicted by a page, and not answered yet. */
	checks: FactCheck[];
}
export interface TurnMessage { kind: 'REASON' | 'OBJECTION' | 'REPLY' | 'MEANING'; target?: UUID; concept?: string; text: string; step?: { thesis?: string; granted?: string }; issues?: UUID[]; objection_type?: ObjectionType }
/** The debates that were opened from a debate between agents, and those that its moderator proposes. */
export interface SubQuestions {
	/** `counted`: the summary of the first debate took it up. */
	opened: { id: UUID; question: string; camps: { name: string; text: string }[]; state: 'WAITING' | 'RUNNING' | 'OVER' | 'STOPPED'; turns: number; max_turns?: number; summary?: string; counted: boolean; by_moderator?: boolean; why?: string }[];
	proposed: { id: UUID; question: string; why?: string }[];
	/** Those of the first debate that can come. */
	camps: string[];
	can_open: boolean; can_update: boolean; update_turns?: number;
}
/** An objection to a thesis. `thesis`: the one it comes from, by its step `step`, or when it started. */
export interface ThesisObjection { id: UUID; claim: ClaimRef; thesis: UUID; step?: number; model?: string; person: boolean; objection_type?: ObjectionType }
/** What rules notice in an argument, for the reader to check: it argues from a real case, named by `words`. */
export interface ArgumentHint { argument: UUID; premises: UUID[]; conclusion: UUID; kind: 'EXAMPLE'; words: string }
/** It now holds under a condition, or admits a limit, as these words show. */
export interface ThesisShift { kind: 'CONDITION' | 'CONCESSION'; words: string }
/** A claim followed from what it said at first to what it says now, by the steps that answer the objections to it. */
export interface Thesis {
	id: UUID; text: string; first: string; model?: string; person: boolean; about: { claim: ClaimRef; side: 'FOR' | 'AGAINST'; /** What that claim takes for granted. */ assumed?: boolean }[];
	/** `text`: what the thesis says from there on. `shifts`: how it moved from its last wording, read by rules. */
	steps: { objection: ThesisObjection; words: ClaimRef; text: string; person: boolean; /** What the reply does to the objection. */ reply_type?: ObjectionType; granted?: string; shifts?: ThesisShift[]; created_at: string }[];
	/** Those that wait for an answer. */
	objections: ThesisObjection[]; created_at: string;
}
/** What an agent runs on, when that was asked from the site. */
export type AgentRun = NonNullable<Exchange['run']>;
export interface ComparableDebate { id: UUID; title: string; question: string; created_at: string; close: boolean; compared: boolean }
export interface ComparedPoint {
	id: UUID; kind: 'ANSWER' | 'GRANTED' | 'ISSUE' | 'CLAIM'; text: string; by?: string; granted_by?: string[];
	/** Of a point at stake: where each camp stands in the end. */
	stances?: { camp: string; turn: number; holds: boolean; reason?: string }[];
}
export interface ComparedDebate { id: UUID; title: string; question: string; language: string; model: string; created_at: string; camps: string[]; points: ComparedPoint[] }
/** `relation`: none when only one debate has it. SAME and OPPOSITE were found twice, CLOSE is unsure. `judged`: what the reader who asked says. */
export interface ComparisonMatch {
	number: number; kind: 'POINT' | 'CASE' | 'MEASURE'; name?: string; first: UUID[]; second: UUID[];
	relation?: 'SAME' | 'OPPOSITE' | 'CLOSE'; note?: string; judged?: boolean;
}
export interface Comparison { id: UUID; model: string; created_at: string; mine: boolean; outdated?: boolean; can_run?: boolean; run?: AgentRun & { state: Exclude<AgentRun['state'], 'WAITING'> }; matches: ComparisonMatch[] }
/** Two debates of agents side by side, the older one first. */
export interface ComparisonView { debates: [ComparedDebate, ComparedDebate]; found?: Comparison; waiting?: Comparison }
/** What is said in a turn of a resolution: only what its kind calls for, or nothing when it was passed or erased. */
export interface ResolutionContent {
	pivots?: ResolutionPivot[];
	/** `pivot`: which one of that side, from 1. SHOWN: a page shows what would change its mind. */
	findings?: { side: string; pivot: number; verdict: 'SHOWN' | 'REFUTED' | 'NOT_FOUND'; finding: string; url?: string; source?: string }[];
	situation?: SourcedFact[];
	proposal?: ResolutionProposal; judgements?: ResolutionJudgement[]; conclusion?: ResolutionConclusion;
}
export interface ResolutionPivot { point: string; kind: 'FACT' | 'VALUE'; change: string }
export interface ResolutionProposal { title: string; text: string; measures: string[]; conditions: string[]; losses: { side: string; text: string }[]; fails_if: string }
/** `proposal`, here and below: the place of its side in the resolution, from 1. */
export interface ResolutionJudgement { proposal: number; verdict: 'ACCEPT' | 'CONDITION' | 'REFUSE'; text?: string; unsourced?: string[] }
/** Either one proposal, or a choice between several. An objection that is not `answered` still stands. */
export interface ResolutionConclusion {
	text: string; proposal?: number; choices?: { value: string; proposal: number; why: string }[]; confidence: 'LOW' | 'MEDIUM' | 'HIGH'; because: string;
	changes: string[]; answered: { proposal: number; side: string; text: string }[];
	weighed?: { side: string; pivot: number; text: string }[]; left_out?: { proposal: number; measure: number; text: string }[];
	plan?: ResolutionPlan; sources?: SourcedFact[]; // its texts cite the first as [1]
}
export interface SourcedFact { text: string; url: string; source?: string }
export interface ResolutionPlan {
	start?: string; goals: { goal: string; start: string }[]; steps: { when: string; who: string; what: string }[]; cost?: { estimate: string; basis: string };
	reach?: string; amounts?: { amount: string; why: string }[]; priorities: string[];
}
export type ResolutionStepKind = 'PIVOT' | 'FACTS' | 'PROPOSAL' | 'TRIAL' | 'CONCLUSION';
/** Agents that look for a way out of a debate that is over. `sides`: FOR and AGAINST, or the names of the camps. `mine`: the reader
    speaks for `held_side`. `outdated`: the agents debated again since. */
export interface Resolution {
	id: UUID; model: string; by?: string; sides: string[]; held_side?: string; mine: boolean; max_turns: number;
	steps: { number: number; kind: ResolutionStepKind; side?: string; person: boolean; content: ResolutionContent }[];
	next?: { number: number; kind: ResolutionStepKind; side?: string; person: boolean };
	outdated: boolean; can_stop: boolean; can_run?: boolean; run?: AgentRun; created_at: string; ended_at?: string;
}
/** `turns`: what one would take, at most. */
export interface ResolutionView { found?: Resolution; waiting?: Resolution; can_start: boolean; turns: number }
/** A program that stays open on the computer of the reader, to run agents from the site (scripts/connector.py). */
/** A model that a connector can speak with. `limit`: the tokens after which an exchange stops. */
export interface LlmOffer { name: string; paid: boolean; searches: boolean; limit?: number }
export interface LlmConnector { id: UUID; name: string; open: boolean; created_at: string; last_seen_at?: string; models?: LlmOffer[] }
export interface LlmKey { id: UUID; model: string; created_at: string; last_used_at?: string }
export interface VocabularyLabel { id: UUID; text: string; shared: boolean; added_by?: string }
export interface VocabularyTerm {
	key: string; kind: 'CONCEPT' | 'ACTION'; definition?: string; labels: VocabularyLabel[]; broader: string[]; part_of: string[];
}
/** A link type is an open string: new ones are drawn without a change here (see vocabulary.ts). */
export interface VocabularyEdge { source: string; target: string; type: string; directed: boolean }
export interface VocabularyNode { key: string; kind: string; labels: VocabularyLabel[]; definition?: string; place: boolean }
export interface VocabularyGraph { nodes: VocabularyNode[]; edges: VocabularyEdge[] }
/** A definition on the way from a notion down to the basic ones; word offsets are code points. */
export interface VocabularyDefinition {
	key: string; name: string; kind: string; definition: string; words: { start: number; end: number; target: string }[];
	basic: boolean; distance: number; steps?: number;
}
export type VocabularyRelation = 'SAME_AS' | 'BROADER' | 'PART_OF' | 'NEW';
export interface SimilarStatement { id: UUID; text: string; kind: StatementKind; score: number; method: string }
/** `concluded_at`: on the page of a claim only. */
export interface LinkedDebate { id: UUID; title: string; question: string; concluded_at?: string }
/** A claim of a debate that another one has too, and what is made of it there: on the day it was concluded, or now. */
export interface ClaimElsewhere {
	claim_id: UUID; canonical_id: UUID; statement_id: UUID; text: string; debate: LinkedDebate;
	standing?: AnswerStanding; reasons: number; objections: number; removable: boolean;
}
export interface DebateRef { id: UUID; title: string; concluded_at?: string; archived?: boolean; models_only?: boolean; documents?: boolean }
export interface StatementDetail {
	statement: Statement; versions: Statement[]; sources: SourceLink[]; occurrences: Occurrence[];
	relations: StatementRelation[]; similar: SimilarStatement[];
	/** Debates this statement is part of (readable ones only). */
	debates: DebateRef[];
	/** Who made the claim, whoever revised it since. */
	author?: UUID;
	/** The model that proposed the claim, empty when its name was erased. */
	llm?: string;
	trust?: TrustIndicator;
}

/** What the sources on file say (subjective logic, §9) — never a verdict on truth. */
export interface TrustIndicator {
	label: 'UNSOURCED' | 'WEAK' | 'SUPPORTED' | 'CONTESTED' | 'MIXED';
	belief: number; disbelief: number; uncertainty: number; expected: number;
	supporting: number; contesting: number; context: number; retracted?: number;
	independent_groups: number; dependent_merged?: number; assumptions: string[];
}

export interface SearchStatement { id: UUID; text: string; kind: StatementKind; score: number; debates: DebateRef[] }
export interface SearchResults { query: string; debates: Debate[]; statements: SearchStatement[] }

export interface Inference {
	id: UUID; debate_id: UUID; scheme: string; scheme_version: string; premise_ids: UUID[]; conclusion_id: UUID;
	review_status: ReviewStatus; created_by?: UUID; assistant_trace?: Record<string, unknown>; value_ids: UUID[];
}

export interface Conflict {
	id: UUID; debate_id: UUID; kind: ConflictKind; source_inference_id?: UUID; source_statement_id?: UUID;
	target_statement_id?: UUID; target_inference_id?: UUID; review_status: ReviewStatus; rationale?: string; created_by?: UUID;
}

export interface CriticalQuestion {
	id: UUID; inference_id?: UUID; scheme: string; catalog_id?: string; prompt: string;
	status: 'OPEN' | 'ANSWERED' | 'CONCEDED'; answer_statement_id?: UUID; answered_by?: UUID;
	answer_assessment: 'UNASSESSED' | 'SETTLED' | 'PARTLY_SETTLED' | 'NOT_SETTLED' | 'DISPUTED';
	verdicts?: { settles: number; partly: number; does_not_settle: number }; my_verdict?: Verdict; task_id?: UUID;
}
export type Verdict = 'SETTLES' | 'PARTLY' | 'DOES_NOT_SETTLE';

export interface ResearchTask {
	id: UUID; title: string; description: string; closure_criteria: string; due_at?: string;
	status: 'OPEN' | 'IN_PROGRESS' | 'DONE' | 'ABANDONED';
	/** What it last came to. Still there when somebody took it up again. */
	outcome?: { status: 'DONE' | 'ABANDONED'; note: string; author: string; created_at: string };
}

/** A decision on an argument or an objection. */
export interface Review {
	reviewer_id: UUID; reviewer: string; decision: ReviewStatus; reason?: string; created_at: string;
	/** What the author said against a refusal, asking for another opinion. */
	reply?: string;
	/** A claim it is about was reworded since: it still counts, and can be checked again. */
	outdated: boolean;
}
/** `created_by`: who made the claim or proposed the argument. `canonical_id`: what a claim keeps when it is reworded. */
export interface GraphNode {
	id: string; type: 'STATEMENT' | 'INFERENCE' | 'CRITICAL_QUESTION' | 'SOURCE'; label: string; kind?: string; status?: string;
	created_by?: UUID; canonical_id?: UUID; reviews?: Review[];
	/** Of a claim: like in StatementDetail. */
	llm?: string;
	/** Of an argument: how many of its critical questions are open, whether they are in the graph or not. */
	open_questions?: number;
	/** Of a claim: the wording of the question that it was written under, when there is a later one. */
	question?: number;
}
/** `former`: what the target said then, if it was reworded since. `scheme`: the type of a premise that has its own. The rest is about objections: who made it, and why. */
/** What an objection does: its target has to be given up, is not shown, or can be held with it. None: nobody said. */
export type ObjectionType = 'CONTRADICTION' | 'DOUBT' | 'LIMIT';
/** `TARGET`, who wrote what it aims at, disputes the type until an `ARBITER` decides. `side`: that of an agent. */
export interface ObjectionTypeSaid { said_by: 'AUTHOR' | 'TARGET' | 'ARBITER'; type: ObjectionType; reason?: string; side?: string; by?: string; created_at: string }
export interface GraphEdge {
	id: string; source: string; target: string; type: string; status?: string; scheme?: string; assumed?: boolean; former?: string;
	created_by?: UUID; rationale?: string; reviews?: Review[];
	/** Of an objection: what it does, and what was said of that, oldest first. */
	objection_type?: ObjectionType; types?: ObjectionTypeSaid[];
}
/** Two claims that the rules read as the same. `of` would stand for both. */
export interface LikelyRepeat { claim: ClaimRef; of: ClaimRef; reasons: string[] }
/** A claim said to say the same as another. */
export interface Repeat { id: UUID; claim_id: UUID; of_id: UUID; status: ReviewStatus }
/** What its author took back. `claims`: the claim, the reasons of the argument, or the claim that objects. */
export interface WithdrawnItem {
	id: UUID; kind: 'CLAIM' | 'ARGUMENT' | 'OBJECTION'; claims: ClaimRef[]; about?: ClaimRef; withdrawn_by?: UUID; withdrawn_at: string;
}
/** The debate as it stands: what was withdrawn is listed apart. `total_arguments`: with those left out of a `truncated` graph. */
export interface Graph { nodes: GraphNode[]; edges: GraphEdge[]; withdrawn: WithdrawnItem[]; truncated: boolean; total_arguments: number }

export interface Value { id: UUID; name: string; domain: string; definition: string }
export interface ValueProfile { id: UUID; name: string; priorities: UUID[]; is_public: boolean; owner_id?: UUID }

export interface EvaluationResult {
	engine_version: string; snapshot_hash: string; semantics: Semantics; value_profile_id?: string; complete: boolean;
	statements: { statement_id: UUID; kind: string; editorial_status: string; dialectical_status: string; arguments: string[] }[];
	attacks: { conflict_id: UUID; kind: string; from: string; to: string; defeat: boolean; reason: string }[];
	disagreements: { conflict_id: UUID; type: string; rationale: string }[];
	dependencies: { kind: string; members: string[]; note: string }[];
	pivots: { change: string; affected_statements: UUID[]; description: string }[];
	dimensions: Record<string, number>;
	explanation: string[];
	extensions?: string[][];
}
export interface Evaluation {
	id: UUID; debate_id: UUID; snapshot_id?: UUID; job_id?: UUID; semantics: string; value_profile_id?: UUID;
	status: 'PENDING' | 'COMPLETE' | 'PARTIAL' | 'FAILED'; engine_version: string; result?: EvaluationResult;
	created_at: string; completed_at?: string;
}

export interface Scheme { id: string; version: string; name: string; description: string; critical_questions: { id: string; prompt: string }[] }

export interface Capabilities {
	review: boolean; review_reason?: string; moderate: boolean; admin: boolean;
	/** platform: every report; groups: reports about the debates of groups one moderates. */
	moderate_scope?: 'platform' | 'groups' | 'none';
}
export interface User { id: UUID; handle: string; role: string; created_at: string; capabilities?: Capabilities; settings?: UserSettings }

export type NotificationType = 'OBJECTION' | 'QUESTION_ANSWERED' | 'ANSWER_ASSESSED' | 'PROPOSAL_VALIDATED' | 'PROPOSAL_REJECTED' | 'BREAKDOWN_READY' | 'REPLY' | 'RESEARCH_ENDED' | 'DEBATE_CONCLUDED' | 'DEBATE_REOPENED' | 'QUESTION_REWORDED' | 'WORDING_PROPOSED' | 'CLAIM_REPEATS' | 'YOUR_TURN' | 'FACT_CHANGED' | 'FACT_DUE' | 'PREDICTION_DUE' | 'MODERATION';
export interface Notification {
	id: UUID; type: NotificationType; debate_id?: UUID; subject_type: string; subject_id: UUID;
	statement_id?: UUID; text?: string; actor_handle?: string; created_at: string; read: boolean;
	/** Why a proposal was refused. */
	reason?: string;
}
export interface NotificationList { items: Notification[]; unread: number; awaiting_review: { debate_id: UUID; title: string; count: number }[] }

export type ModerationActionKind = 'HIDE' | 'RESTORE' | 'RETRACT' | 'WARN' | 'SUSPEND' | 'REINSTATE' | 'DISMISS' | DebateAction;
/** What moderation does with a whole debate. */
export type DebateAction = 'ARCHIVE' | 'UNARCHIVE' | 'DELETE' | 'UNDELETE';
export interface DebateSetAside {
	id: UUID; title: string; question: string; author_handle: string; state: 'ARCHIVED' | 'DELETED'; since: string; moderator_handle?: string; reason?: string;
}
export interface ModerationReportView {
	id: UUID; target_type: 'contribution' | 'statement' | 'conflict' | 'claim_set' | 'user'; target_id: UUID; reason: string; details?: string;
	status: string; created_at: string; reporter_handle: string; reports_on_target: number; target_text: string; edited_since?: boolean;
	target_author?: string; target_hidden?: boolean; debate_id?: UUID;
}
export interface ModerationAction {
	id: UUID; report_id?: UUID; moderator_handle: string; action: ModerationActionKind; target_type: string; target_id: UUID;
	debate_title?: string; affected_handle?: string; reason: string; appeal_status: 'NONE' | 'PENDING' | 'UPHELD' | 'REVERSED';
	appeal_text?: string; appeal_reason?: string; created_at: string;
}
export type ReportReason = 'HARASSMENT' | 'SPAM' | 'MISINFORMATION_PROCESS' | 'PRIVACY' | 'OTHER';

export interface CrucialQuestion {
	question_id: UUID; prompt: string; inference_id: UUID; conclusion_id: UUID;
	would_change: UUID[]; affects_main_claim: boolean; dependents: number;
}

export interface SummarySegment { text: string; ref?: { id: string; type: 'STATEMENT' | 'INFERENCE' | 'CRITICAL_QUESTION' | 'CONFLICT' } }
export interface SummaryItem { tone: 'neutral' | 'stands' | 'fails' | 'undecided' | 'agreed' | 'disputed' | 'limit' | 'pending' | 'missing'; segments: SummarySegment[] }
export interface DebateSummary {
	question: string; headline: SummarySegment[];
	sections: { key: 'claims' | 'agreed' | 'disputed' | 'limits' | 'missing'; title: string; items: SummaryItem[]; more: number }[];
	counts: Record<string, number>; semantics: string; snapshot_hash: string; engine_version: string; generated_at: string; caveat: string;
}

export type WhatIfChangeType = 'REFUTE_OBJECTION' | 'UPHOLD_OBJECTION' | 'REJECT_ARGUMENT' | 'ACCEPT_ARGUMENT' | 'CONCEDE_QUESTION' | 'SWAP_VALUES';
export interface WhatIfChange {
	type: WhatIfChangeType; target_id?: string; subject_statement_id?: UUID; object_statement_id?: UUID; values?: UUID[]; prompt?: string;
}
export interface WhatIfSet { changes: WhatIfChange[]; new_status: string; also_changes: UUID[] }
export interface WhatIf {
	statement_id: UUID; current_status: string; max_changes: number; candidates: number; checked: number; complete: boolean; sets: WhatIfSet[];
}

export type DiscoveryKind = 'INDEPENDENT_SOURCE' | 'QUESTION_ANSWERED' | 'CENTRAL_OBJECTION' | 'CLARIFICATION';
export interface DiscoveryItem {
	id: string; kind: DiscoveryKind; debate: { id: UUID; title: string }; statement_id: UUID; text: string; detail?: string; question?: string;
	role?: string; level?: number; at: string; actor_handle?: string; reasons: string[];
}

export type ReputationTask = 'ARGUMENTS' | 'OBJECTIONS' | 'ANSWERS' | 'SOURCES' | 'REVIEWS';
export type ReputationDomain = 'EMPIRICAL' | 'NORMATIVE' | 'CONCEPTUAL' | 'OTHER';
export interface ReputationMeasure { task: ReputationTask; domain: ReputationDomain; proposed: number; accepted: number; rejected: number; pending: number }
export interface UserProfile {
	handle: string; joined_at: string; contributions: number; debates: number; reputation: ReputationMeasure[];
	recent: { id: UUID; debate: { id: UUID; title: string }; text: string; created_at: string }[];
}

export type IntegritySignalKind = 'REPEATED_TEXT' | 'IDENTICAL_ATTACKS' | 'ACCOUNTS_CREATED_TOGETHER' | 'ONE_SOURCE_MANY_CITATIONS' | 'RECIPROCAL_VALIDATION';
export interface IntegritySignal {
	key: string; kind: IntegritySignalKind; accounts: string[]; count: number; first_at: string; last_at: string;
	items: { type: string; id: UUID; text?: string; debate_id?: UUID }[];
}

/** `answers`: the main claims are the answers to the question that the debate lists, in order. */
export interface Standing { statuses: Record<UUID, string>; main_claims: UUID[]; answers?: boolean }

/** An argument for an answer, or an objection to it. A pending one waits for a review and does not count yet. */
export interface AnswerMove { id: UUID; claims: { id: UUID; text: string }[]; author?: string; /** `LIMITS`: an objection that leaves its target standing, with a limit. */ state: 'HOLDS' | 'LIMITS' | 'UNDECIDED' | 'PENDING' | 'DEFEATED'; objection_type?: ObjectionType; /** By the side whose answer it contradicts. */ admitted?: boolean }
/** A possible answer to the question of a debate. Unargued: no reviewed argument yet, nor an objection that holds. */
export interface DebateAnswer {
	statement_id: UUID; text: string; kind: StatementKind; author?: string; standing: 'UNARGUED' | 'ACCEPTED' | 'REJECTED' | 'UNDECIDED';
	reasons: AnswerMove[]; objections: AnswerMove[]; removable: boolean;
}
/** A claim that bears on no answer. `with`: how many others would follow it. */
export interface UnlinkedClaim { statement_id: UUID; text: string; kind: StatementKind; author?: string; with: number }
/** `suggested`: only while the debate lists no answer. */
export interface DebateAnswers { answers: DebateAnswer[]; unlinked: UnlinkedClaim[]; suggested: { text: string; statement_id?: UUID }[] }

/** A claim that an answer rests on, or the answer. `status`: whether it stands. */
export interface SupportClaim { id: UUID; text: string; status: 'ACCEPTED' | 'REJECTED' | 'UNDECIDED' }
/** A reviewed link. The premises of one argument share its id. `UNDERCUT`: disputes the reasoning that starts from the claim. */
export interface SupportLink { id: UUID; kind: 'REASON' | 'OBJECTION' | 'UNDERCUT'; from: UUID; to: UUID; /** The argument takes it for granted. */ assumed?: boolean; /** It leaves its target standing, with a limit. */ limits?: boolean; objection_type?: ObjectionType; /** By the side whose answer it contradicts. */ admitted?: boolean }
/** What an answer rests on, itself first. `pivots`: the claims, alone or by two, that change its fate if refuted; `searched`: every group up to that size was tried. */
export interface AnswerSupport { statement_id: UUID; standing: AnswerStanding; claims: SupportClaim[]; links: SupportLink[]; pivots: UUID[][]; searched: number }
/** What a moderator said of two answers: whether they can both be right. Nothing checks it. */
export interface AnswerRelation { first: UUID; second: UUID; exclusive: boolean; reason: string; model: string }
export interface DebateSupport { answers: AnswerSupport[]; relations: AnswerRelation[]; checks: FactCheck[]; open_questions: number; awaiting_review: number }

/** A claim said for a view, or against it. `plain`: the same as a short question. */
export interface PointSaying { id: UUID; text: string; plain?: string; author?: string; llm?: string; camp?: string; /** By the reader. */ accepted: boolean }
/** One of the views that a point opposes. `text`: what it proposes; without it, `answer` is what its camp defends in the whole debate. `stand`: whether it holds the claim of the point. */
export interface PointView { key: string; stand?: boolean; text?: string; reason?: string; camps: string[]; author?: string; answer?: string; for: PointSaying[]; against: PointSaying[] }
/** What a message does: a reason for a view, an objection to a claim or a limit to it, or nothing of that. */
export interface PointPlace { view?: string; answers?: UUID; limits?: boolean }
export interface PointPost { id: UUID; author: string; mine: boolean; text: string; created_at: string; place: PointPlace; /** It added a view. */ adds: boolean; claim?: PointSaying; answered?: ClaimRef }
/** `claim`: what the camps agree with or not, when `text` asks a question about it, whose yes can be their no. */
export interface Point { id: UUID; kind: 'ISSUE' | 'QUESTION' | 'CLAIM'; text: string; claim?: string; settled: boolean; result?: string; /** The view that the reader takes: nobody else knows. */ choice?: string; views: PointView[]; posts: PointPost[] }
/** What others did since the reader last came. */
export interface PointNews {
	since: string; replies: { to: ClaimRef; saying: PointSaying; objects: boolean; point?: UUID }[]; moved: { camp: string; point: UUID; text: string; before?: string; after: string }[];
	settled: ClaimRef[]; views: { point: UUID; text: string; author?: string }[]; others: number;
}
/** `more`: how many other open points are left out. */
export interface DebatePoints { points: Point[]; more: number; news?: PointNews }
export interface InOrder { id: UUID; kind: 'POST' | 'CLAIM'; author?: string; llm?: string; camp?: string; text: string; mine: boolean; created_at: string; answers?: string }

/** What becomes of an answer with what the reader said. DOUBTFUL: an objection is still open. UNSUPPORTED: they refuse its reasons. */
export type OwnFate = 'FOLLOWS' | 'FOLLOWS_WITH_LIMITS' | 'DOUBTFUL' | 'SET_ASIDE' | 'UNSUPPORTED' | 'OPEN';
/** What the reader answered in a debate, for them only. No `agrees`: they do not know. */
export interface OwnChoices {
	lean?: UUID; claims: { id: UUID; agrees?: boolean }[]; objections: { id: UUID; effect: 'FELLS' | 'LIMITS' | 'UNSURE' }[];
	pairs: { first: UUID; second: UUID; together: boolean }[];
}
/** `reasoning`: it objects to what is drawn from `to`. No `effect`: they have not said it. */
export interface OwnMove { id: UUID; claims: UUID[]; to: UUID; reasoning?: boolean; state: 'AGREED' | 'REFUSED' | 'OPEN'; effect?: OwnChoices['objections'][number]['effect'] }
export interface OwnAnswer { statement_id: UUID; fate: OwnFate; reasons: OwnMove[]; objections: OwnMove[] }
export interface OwnView {
	/** `plain`: the same in short words, that an agent wrote. Who wrote a claim is told once the reader answered about it. */
	choices: OwnChoices; claims: { id: UUID; text: string; plain?: string; author?: string; llm?: string }[];
	answers: OwnAnswer[]; replies: OwnMove[]; weigh?: OwnMove; next?: { claim: UUID; reply_to?: UUID };
	hinges: { claim: UUID; answer: UUID; fate: OwnFate }[]; exclusive: AnswerRelation[]; checks: FactCheck[];
	/** Worded again since they answered. */
	asked_again: ClaimRef[];
}

/** What people take a word to mean: a claim, with what is said of it and what follows from it. */
export interface ConceptMeaning {
	statement_id: UUID; canonical_id: UUID; text: string; author?: string; model?: string; reasons: AnswerMove[]; objections: AnswerMove[];
	implications: { id: UUID; claim: { id: UUID; text: string }; author?: string; reviewed: boolean }[]; removable: boolean;
}
/** A claim that uses the word. `follows`: nobody said in which sense, but it follows from that meaning. */
export interface ConceptUse { claim: { id: UUID; text: string }; meaning_id?: UUID; follows: boolean; settable: boolean }
export interface Concept { id: UUID; name: string; author?: string; meanings: ConceptMeaning[]; uses: ConceptUse[]; removable: boolean }
export interface ConceptClash { concept_id: UUID; kind: 'ARGUMENT' | 'OBJECTION'; id: UUID; from: { id: UUID; text: string }; from_meaning: UUID; to: { id: UUID; text: string }; to_meaning: UUID }
export interface DebateConcepts {
	concepts: Concept[];
	/** Arguments and objections whose two sides take a word in different senses. */
	clashes: ConceptClash[];
	/** Objections between two sides that each gave a word a meaning of their own, and use it. Nobody said in which sense. */
	likely_clashes: ConceptClash[];
	suggested: { name: string; definition?: string }[];
	can_start_arguing: boolean;
}

/** A file that a group linked to a private debate. Tables have `sheets`, the others passages. */
export interface DebateDocument {
	id: UUID; name: string; kind: 'PDF' | 'DOCX' | 'XLSX' | 'CSV' | 'TEXT' | 'SITE'; size: number; pages: number; passages: number;
	sheets: { name: string; columns: number; rows: number }[]; added_by: string; created_at: string; citations: number; removable: boolean;
	/** Agents may read it. */
	for_agents: boolean;
	/** Where it was copied from, when it was added. */
	url?: string;
}
/** `next`: from where to ask for more. */
export interface DocumentPart {
	document: DebateDocument; passages: { position: number; page: number; number: number; title: boolean; text: string }[];
	rows: { number: number; cells: string[] }[]; next?: number; citations: DocumentCitation[];
}
/** What a claim quotes. Without its document, which was deleted, nothing is left of the quote. */
export interface DocumentCitation {
	id: UUID; debate_id: UUID; debate: string; statement_id: UUID; claim: string; document_id?: UUID; document?: string; document_debate_id?: UUID;
	position?: number; page?: number; number?: number; heading?: string; quote?: string;
	sheet?: number; sheet_name?: string; cells?: string; values?: string[][]; formula?: string; result?: string;
	cited_by: string; created_at: string; removable: boolean;
}
/** Something that agents were given of a document. Without its document, which was deleted, only the turn is left. */
export interface DocumentSent {
	debate_id: UUID; debate: string; exchange_id: UUID; turn: number; kind: 'OUTLINE' | 'PASSAGES' | 'RESULT'; created_at: string;
	document_id?: UUID; document?: string; document_debate_id?: UUID; position?: number; last_position?: number; page?: number; number?: number;
	heading?: string; last_page?: number; last_number?: number; sheet?: number; sheet_name?: string; cells?: string; formula?: string; result?: string;
}

export type AnswerStanding = DebateAnswer['standing'];
/** A claim, with what is said of it. `elsewhere`: that is told at another place. */
export interface SynthesisPoint { claim: UUID; threads?: SynthesisThread[]; elsewhere?: boolean }
/** One thing said of a claim. A reply answers a question asked about the reasoning, and a conceded question grants its point. */
export interface SynthesisThread {
	kind: 'REASON' | 'OBJECTION' | 'REPLY' | 'CONCEDED'; id: UUID; state: AnswerMove['state']; objection_type?: ObjectionType;
	nature?: 'EMPIRICAL' | 'INFERENTIAL' | 'AXIOLOGICAL' | 'DEFINITIONAL'; points?: SynthesisPoint[];
	/** What is said of how an argument concludes. */
	reasoning?: SynthesisThread[];
}
export interface SynthesisClaim { id: UUID; canonical_id: UUID; text: string; kind: StatementKind; sources: { id: UUID; role: string }[] }
export interface Conclusion { number: number; concluded_at: string; concluded_by: string; reopened_at?: string; reopened_by?: string; reopened_for?: string }
/** What a debate comes to. Without its `conclusion`, it changes with the debate. */
export interface Synthesis {
	engine: string; snapshot_hash: string; question: string; conclusion?: Conclusion; conclusions: Conclusion[];
	/** The answers are those the debate lists. Otherwise, the claims it argues for. */
	listed: boolean; answers: (SynthesisPoint & { standing: AnswerStanding })[]; definitions: SynthesisPoint[];
	/** Still open. `decisive`: the answer would change what holds. */
	questions: { id: UUID; claim: UUID; decisive: boolean }[];
	unlinked: UUID[]; research: { id: UUID; title: string }[]; people: string[];
	counts: { claims: number; arguments: number; objections: number; pending: number };
	claims: SynthesisClaim[]; prompts: Record<UUID, string>; sources: Source[];
}

export interface IdeaRef { id: UUID; name: string }
export interface IdeaMap {
	/** The most discussed first. */
	ideas: (IdeaRef & { claims: number; debates: number })[];
	links: { a: UUID; b: UUID; claims: number }[];
	/** Those that come back and have no page. `like`: an idea that it may be another name of. */
	expressions: { name: string; claims: number; debates: number; like?: IdeaRef }[];
}
export interface IdeaClaim { id: UUID; debate_id: UUID; text: string; camp?: string; role?: 'FOR' | 'AGAINST' | 'MODERATOR' | 'CAMP'; check?: { id: UUID; verdict: (typeof FACT_VERDICTS)[number] } }
export interface IdeaDebate { id: UUID; title: string; question: string; larger?: string; created_at: string; state: 'OPEN' | 'RUNNING' | 'OVER' | 'CONCLUDED'; claims: number }
/** What the debates that the reader can see say of an idea. */
export interface IdeaPage extends IdeaRef {
	definition?: string; other_names: { id?: UUID; name: string; removable: boolean }[]; broader?: string; claims: number;
	debates: IdeaDebate[]; neighbours: (IdeaRef & { claims: number; examples: IdeaClaim[] })[];
	issues: { text: string; debates: UUID[]; stances: { debate_id: UUID; camp: string; holds: boolean; reason?: string }[] }[];
	cases: { place: string; claims: IdeaClaim[] }[];
	agreed: { claim: IdeaClaim; debates: UUID[]; by: { debate_id: UUID; camp?: string; role?: IdeaClaim['role'] }[] }[];
	can_define: boolean; can_close: boolean;
}

/** The calculation that a debate argues about (lib/calc.ts). */
export type CalcKind = 'decision' | 'sourced' | 'estimated' | 'assumed';
export interface CalcValue { id: string; name: string; unit: string; kind: CalcKind; value: number; low?: number; high?: number; url?: string; quote?: string; note?: string; /** Looked up online, where no page gave it. */ sought?: boolean }
export interface CalcLine { id: string; name: string; unit: string; formula: string; note?: string }
/** `start` and `change` are formulas. */
export interface CalcStock { id: string; name: string; unit: string; start: string; change: string; note?: string }
export interface CalcModel {
	years: [number, number];
	outcome: { id: string; name: string; unit: string; year: number; goal: number; goal_direction: 'at_least' | 'at_most'; why?: string };
	values: CalcValue[]; lines: CalcLine[]; stocks: CalcStock[]; left_out: string[];
}
export interface CalcChange extends Partial<Omit<CalcValue, 'id'>> {
	op: 'set' | 'add' | 'remove'; part?: 'value' | 'line' | 'stock'; id: string; why?: string; formula?: string; start?: string; change?: string;
}
export interface CalcVersion {
	id: UUID; name: string; answer: string; /** Before the critiques, if it was worded again since. */ first_answer?: string; reading?: string; left_out: string[]; changes: CalcChange[]; /** Before any critique. */ first_changes: CalcChange[];
	/** What was corrected for everybody, where it keeps its own; `why` once its author said so. */ behind: { id: string; why?: string }[];
	author?: string; model?: string; created_at: string; can_delete: boolean; can_reply: boolean;
}
export type CalcVerdict = 'ACCEPT' | 'PARTLY' | 'REFUSE';
export interface CalcCritique {
	id: UUID; /** What all share, without it. */ version_id?: UUID; kind: 'VALUE' | 'OMISSION' | 'CALCULATION'; target?: string; text: string; changes: CalcChange[];
	/** The outcome when it was written, without its changes and with them. */ was?: number; would?: number; url?: string; quote?: string;
	/** The camp that speaks. */ speaker?: string; author?: string; model?: string; created_at: string; can_delete: boolean; can_reply: boolean;
	reply?: { verdict: CalcVerdict; text?: string; changes: CalcChange[]; /** What it agrees to could not be made: the results do not count it. */ not_applied?: boolean; author?: string; model?: string; created_at: string };
}
export interface DebateCalculation {
	shared?: CalcModel; first?: CalcModel; author?: string; model?: string; created_at?: string;
	can_write: boolean; can_add: boolean; can_criticize: boolean; can_delete: boolean; versions: CalcVersion[]; critiques: CalcCritique[];
}
export interface NewCalcCritique { version_id?: UUID; kind: CalcCritique['kind']; target?: string; text: string; changes?: CalcChange[]; url?: string }

/** What the sides of a debate expect to see by some date (lib/predictions.ts). */
export type ForecastVerdict = 'HELD' | 'MISSED' | 'TOO_CLOSE' | 'AMBIGUOUS';
export type PredictionNeed = 'PAGE' | 'LATER_DATE' | 'FORECAST' | 'DISAGREEMENT' | 'REPLIES' | 'NEW_FORECASTS';
export type PredictionOutcome = 'READ' | 'VOID' | 'NOT_FOUND';
export interface PredictionReading { label?: string; value: number }
export interface NewPrediction { past: boolean; measure: string; unit: string; margin: number; start?: string; url?: string; backup_url?: string; due: string; void_if: string }
export interface NewForecast { side: string; low?: number; high?: number; why: string; said_on?: string; said_url?: string }
export interface Forecast extends Omit<NewForecast, 'why'> {
	id: UUID; why?: string; /** Written before the measure changed. */ stale: boolean; verdict?: ForecastVerdict; afterwards?: string; author?: string; model?: string; written_at: string;
	can_change: boolean; can_explain: boolean;
}
export interface PredictionObjection {
	id: UUID; /** To how the figure was read, or else to the measure. */ to_result: boolean; text: string; author?: string; model?: string; created_at: string;
	replied?: boolean; reply?: string; replier?: string; can_reply: boolean;
}
export interface Prediction extends NewPrediction {
	id: UUID; author?: string; model?: string; created_at: string; sealed_at?: string; needs: PredictionNeed[]; separates: boolean; forecasts: Forecast[]; objections: PredictionObjection[];
	result?: { outcome: PredictionOutcome; readings: PredictionReading[]; url?: string; note?: string; reader?: string; model?: string; read_at: string; contestable_until: string; settled_at?: string; settled_why?: string; settler?: string };
	can_change: boolean; can_forecast: boolean; can_object: boolean; can_seal: boolean; can_read: boolean; can_settle: boolean;
	opens_page: boolean; can_open_page: boolean; page?: { read_at: string; url: string; passage?: string; trouble?: 'GONE' | 'SILENT' | 'UNREADABLE' };
}
export interface DebatePredictions { can_add: boolean; sides: string[]; predictions: Prediction[] }

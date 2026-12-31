import { noteBuild, session } from './session.svelte';
import { i18n, t, tOr } from './i18n.svelte';
import { track } from './pending';
import type {
	ArgumentHint,
	AcceptedInDebate, AnalysisPreview,
	ApiError, Conflict, ContributionAccepted, CriticalQuestion, Debate, DebateSettings, Evaluation, Feed, Graph, Inference,
	ClaimElsewhere, LikelyRepeat, ComparableDebate, ComparisonView, ResolutionContent, ResolutionView, LinkedDebate, Repeat, SourceCreate, SourceFound, ContributionVersion, Job, ResearchTask, Scheme, ShownSet, Statement, StatementDetail, Suggestion, Value, ValueProfile, ConflictKind,
	Semantics, Side, StatementKind, SourceLink, BreakdownResult, BreakdownReview, Verdict, DebateSummary, DebatePoints, DebateSupport, InOrder, PointPlace, DebateCalculation, CalcModel, CalcChange, CalcVerdict, NewCalcCritique, NotificationList, ModerationReportView, ModerationAction,
	ModerationActionKind, DebateAction, DebateSetAside, ReportReason, CrucialQuestion, User, UserSettings, Group, GroupDetail, GroupRole, ClaimReviewImportResult, PlatformMetrics, SearchResults,
	WhatIf, DiscoveryItem, DiscoveryKind, UserProfile, IntegritySignal, Position, Standing, Synthesis, DebateAnswers, DebateConcepts, DebateWordings, Deduction, Exchange, PersonTurn, TurnMessage, Thesis, LlmConnector, LlmKey, LlmProposal, SubQuestions, VocabularyTerm, VocabularyRelation, VocabularyGraph, VocabularyDefinition, ObjectionType
} from './types';
import type { OwnChoices, OwnView, DebateDocument, DocumentCitation, DocumentPart, DocumentSent, IdeaMap, IdeaPage, Participants } from './types';
import type { MySide, SideChoice } from './types';
import type { PageReading, PageWatches } from './types';
import type { DebatePredictions, NewForecast, NewPrediction, PredictionOutcome, PredictionReading } from './types';
import type { Theme } from './themes';

const BASE = '/api/v1';
type Withdrawable = 'contributions' | 'statements' | 'inferences' | 'conflicts';

export class HttpError extends Error {
	constructor(public status: number, public body: ApiError) {
		super(body?.message ?? `HTTP ${status}`);
	}
}

// Every request is reported to the button-feedback tracker (see pending.ts).
function request<T>(method: string, path: string, body?: unknown, keep = true): Promise<T> {
	return track(send<T>(method, path, body, keep));
}

async function send<T>(method: string, path: string, body?: unknown, keep = true): Promise<T> {
	const res = await ask(method, path, body, keep);
	const text = await res.text();
	const data = text ? JSON.parse(text) : null;
	if (!res.ok) throw new HttpError(res.status, data);
	return data as T;
}

/** A file is sent as it is. Anything else is JSON. */
async function ask(method: string, path: string, body?: unknown, keep = true): Promise<Response> {
	// Accept-Language localizes server-written text (overview, catalog, critical questions).
	const headers: Record<string, string> = { Accept: 'application/json', 'Accept-Language': i18n.locale };
	// Dev mode identifies by header; in OIDC mode the session cookie is sent automatically.
	if (session.handle && session.mode !== 'oidc') headers['X-Elenchi-User'] = session.handle;
	const file = body instanceof Blob;
	if (body !== undefined) headers['Content-Type'] = file ? 'application/octet-stream' : 'application/json';
	// Every command is replay-safe (§10.1): a network retry reuses the same key.
	// Not when nothing is created: the server keeps the answer with the key (keep = false).
	if (method === 'POST' && keep) headers['Idempotency-Key'] = crypto.randomUUID();
	const res = await fetch(BASE + path, { method, headers, body: body === undefined || file ? (body as Blob | undefined) : JSON.stringify(body) });
	noteBuild(res);
	return res;
}

async function download(path: string): Promise<Blob> {
	const res = await ask('GET', path);
	if (!res.ok) throw new HttpError(res.status, await res.json());
	return res.blob();
}

export const api = {
	listDebates: (theme?: Theme | null, language?: string, cursor?: string) =>
		request<{ items: Debate[]; next_cursor?: string }>('GET', `/debates?${new URLSearchParams({ ...(theme && { theme }), ...(language && { language }), ...(cursor && { cursor }) })}`),
	/** Those of the debates that the reader sees, most first. */
	setDebateSettings: (id: string, s: DebateSettings) => request<Debate>('PUT', `/debates/${id}/settings`, s),
	setMySettings: (s: UserSettings) => request<User>('PUT', '/users/me/settings', s),
	themes: (language?: string) => request<{ theme: Theme; debates: number }[]>('GET', `/themes${language ? `?language=${language}` : ''}`),
	/** Those of the debates that the reader sees, most first. */
	languages: () => request<{ language: string; debates: number }[]>('GET', '/languages'),
	setThemes: (id: string, themes: Theme[], language?: string) => request<Debate>('PUT', `/debates/${id}/themes`, { themes, language }),
	createDebate: (b: { title: string; question: string; kind: string; language?: string; answers?: string[]; themes?: Theme[]; participants?: Participants; defining?: boolean; group_id?: string; visibility?: 'PUBLIC' | 'PRIVATE' }) =>
		request<Debate>('POST', '/debates', b),
	previewAnalysis: (text: string, language: string) => request<AnalysisPreview>('POST', '/analysis/preview', { text, language }, false),
	exportDebate: (id: string, format: 'aif' | 'jsonld') => request<Record<string, unknown>>('GET', `/debates/${id}/export?format=${format}`),
	importClaimReview: (id: string, doc: unknown) => request<ClaimReviewImportResult>('POST', `/debates/${id}/import/claimreview`, doc),

	/** The answers a question names. */
	readAnswers: (question: string, language: string) => request<{ answers: string[] }>('POST', '/analysis/answers', { question, language }, false),
	/** The debates whose question is close to one being written. */
	similarDebates: (question: string, language: string) => request<LinkedDebate[]>('POST', '/analysis/debates', { question, language }, false),
	/** Its claims that other debates have too. */
	links: (debateId: string) => request<ClaimElsewhere[]>('GET', `/debates/${debateId}/links`),
	/** Says that two claims of different debates are the same. */
	linkClaims: (id: string, other: string) => request<void>('PUT', `/statements/${id}/links/${other}`),
	unlinkClaims: (id: string, other: string) => request<void>('DELETE', `/statements/${id}/links/${other}`),
	/** The claims of a debate that the rules read as the same. */
	likelyRepeats: (debateId: string) => request<LikelyRepeat[]>('GET', `/debates/${debateId}/repeats`),
	/** Says that two claims of a debate are the same, which somebody else may have to confirm, or that they are not. */
	compareClaims: (debateId: string, id: string, other: string, same: boolean) =>
		request<Repeat>('POST', `/debates/${debateId}/repeats`, { statement_id: id, other_id: other, same }),
	reviewRepeat: (debateId: string, id: string, same: boolean) => request<void>('POST', `/debates/${debateId}/repeats/${id}/review`, { same }),
	separateClaims: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/repeats/${id}`),
	answers: (debateId: string) => request<DebateAnswers>('GET', `/debates/${debateId}/answers`),
	/** What each answer rests on, supposing some claims refuted. */
	support: (debateId: string, refuted: string[] = []) =>
		request<DebateSupport>('GET', `/debates/${debateId}/support${refuted.length ? `?${refuted.map((x) => `refuted=${x}`).join('&')}` : ''}`),
	/** The calculation that the debate argues about, its versions and what was said of them. Every change gives it again. */
	calculation: (debateId: string) => request<DebateCalculation>('GET', `/debates/${debateId}/calculation`),
	setCalculation: (debateId: string, model: CalcModel) => request<DebateCalculation>('POST', `/debates/${debateId}/calculation`, model),
	removeCalculation: (debateId: string) => request<void>('DELETE', `/debates/${debateId}/calculation`),
	addCalcVersion: (debateId: string, b: { name: string; answer: string; changes: CalcChange[] }) =>
		request<DebateCalculation>('POST', `/debates/${debateId}/calculation/versions`, b),
	removeCalcVersion: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/calculation/versions/${id}`),
	criticizeCalc: (debateId: string, b: NewCalcCritique) => request<DebateCalculation>('POST', `/debates/${debateId}/calculation/critiques`, b),
	removeCalcCritique: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/calculation/critiques/${id}`),
	replyToCalcCritique: (debateId: string, id: string, b: { verdict: CalcVerdict; text: string; changes: CalcChange[] }) =>
		request<DebateCalculation>('POST', `/debates/${debateId}/calculation/critiques/${id}/reply`, b),
	/** What the sides expect to see by some date. Every change gives them all again, except what takes something away. */
	predictions: (debateId: string) => request<DebatePredictions>('GET', `/debates/${debateId}/predictions`),
	addPrediction: (debateId: string, b: NewPrediction) => request<DebatePredictions>('POST', `/debates/${debateId}/predictions`, b),
	changePrediction: (debateId: string, id: string, b: NewPrediction) => request<DebatePredictions>('PUT', `/debates/${debateId}/predictions/${id}`, b),
	removePrediction: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/predictions/${id}`),
	setForecast: (debateId: string, id: string, b: NewForecast) => request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/forecasts`, b),
	removeForecast: (debateId: string, id: string, forecast: string) => request<void>('DELETE', `/debates/${debateId}/predictions/${id}/forecasts/${forecast}`),
	explainForecast: (debateId: string, id: string, forecast: string, text: string) =>
		request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/forecasts/${forecast}/afterwards`, { text }),
	objectToPrediction: (debateId: string, id: string, text: string) => request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/objections`, { text }),
	replyToPredictionObjection: (debateId: string, id: string, objection: string, text: string) =>
		request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/objections/${objection}/reply`, { text }),
	sealPrediction: (debateId: string, id: string) => request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/seal`),
	openPredictionPage: (debateId: string, id: string, on: boolean) => request<DebatePredictions>('PUT', `/debates/${debateId}/predictions/${id}/page`, { on }),
	setPredictionResult: (debateId: string, id: string, b: { outcome: PredictionOutcome; readings?: PredictionReading[]; url?: string; note?: string }) =>
		request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/result`, b),
	settlePrediction: (debateId: string, id: string, why: string) => request<DebatePredictions>('POST', `/debates/${debateId}/predictions/${id}/settlement`, { why }),
	addAnswer: (debateId: string, b: { text: string } | { statement_id: string }) => request<{ statement_id: string }>('POST', `/debates/${debateId}/answers`, b),
	removeAnswer: (debateId: string, statementId: string) => request<void>('DELETE', `/debates/${debateId}/answers/${statementId}`),
	/** Published as an argument or an objection that someone else reviews. */
	linkToAnswer: (debateId: string, answer: string, side: Side, claim: { text: string } | { statement_id: string }) =>
		request<{ statement_id: string }>('POST', `/debates/${debateId}/answers/${answer}/claims`, { side, ...claim }),
	wordings: (debateId: string) => request<DebateWordings>('GET', `/debates/${debateId}/wordings`),
	/** Of the question, or of an answer. Whoever may not change them proposes them. `was`: what the reader saw. */
	reword: (debateId: string, b: { answer?: string; was: string; text: string; reason?: string; proposal?: string }) =>
		request<DebateWordings>('POST', `/debates/${debateId}/wordings`, b),
	dismissWording: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/wordings/${id}`),
	documents: (debateId: string) => request<DebateDocument[]>('GET', `/debates/${debateId}/documents`),
	addDocument: (debateId: string, file: File) =>
		// Its type is left out: the server looks at the file itself.
		request<DebateDocument>('POST', `/debates/${debateId}/documents?${new URLSearchParams({ name: file.name })}`, new Blob([file]), false),
	copyPage: (debateId: string, url: string) => request<DebateDocument>('POST', `/debates/${debateId}/documents/page`, { url }, false),
	readDocument: (debateId: string, id: string, part: { sheet?: number; from?: number; find?: string } = {}) =>
		request<DocumentPart>('GET', `/debates/${debateId}/documents/${id}?${new URLSearchParams(Object.entries(part).flatMap(([k, v]) => (v ? [[k, String(v)]] : [])))}`),
	documentFile: (debateId: string, id: string) => track(download(`/debates/${debateId}/documents/${id}/file`)),
	deleteDocument: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/documents/${id}`),
	letAgentsRead: (debateId: string, id: string, allowed: boolean) => request<void>('PUT', `/debates/${debateId}/documents/${id}/agents`, { allowed }),
	documentsSent: (debateId: string) => request<DocumentSent[]>('GET', `/debates/${debateId}/documents-sent`),
	/** Words of a passage, or cells of a sheet. Not kept with an idempotency key: the quote goes with the document. */
	citeDocument: (debateId: string, id: string, b: { statement_id: string; position: number; quote: string } | { statement_id: string; sheet: number; cells: string }) =>
		request<void>('POST', `/debates/${debateId}/documents/${id}/citations`, b, false),
	documentCitations: (statementId: string) => request<DocumentCitation[]>('GET', `/statements/${statementId}/document-citations`),
	removeDocumentCitation: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/document-citations/${id}`),
	/** What its words mean. */
	concepts: (debateId: string) => request<DebateConcepts>('GET', `/debates/${debateId}/concepts`),
	addConcept: (debateId: string, b: { name: string; meaning?: string }) => request<{ id: string; statement_id?: string }>('POST', `/debates/${debateId}/concepts`, b),
	removeConcept: (debateId: string, id: string) => request<void>('DELETE', `/debates/${debateId}/concepts/${id}`),
	addMeaning: (debateId: string, id: string, b: { text: string } | { statement_id: string }) =>
		request<{ statement_id: string }>('POST', `/debates/${debateId}/concepts/${id}/meanings`, b),
	removeMeaning: (debateId: string, id: string, meaning: string) => request<void>('DELETE', `/debates/${debateId}/concepts/${id}/meanings/${meaning}`),
	/** Published as an argument or an objection that someone else reviews. */
	linkToMeaning: (debateId: string, id: string, meaning: string, b: { as: 'IMPLICATION' | 'FOR' | 'AGAINST'; text: string }) =>
		request<{ statement_id: string }>('POST', `/debates/${debateId}/concepts/${id}/meanings/${meaning}/claims`, b),
	/** In which sense a claim takes the word; without one, it is not known any more. */
	setConceptUse: (debateId: string, id: string, claim: string, meaning_id?: string) =>
		request<void>('PUT', `/debates/${debateId}/concepts/${id}/uses/${claim}`, { meaning_id }),
	/** Ends the step where only its concepts are discussed. */
	startArguing: (debateId: string) => request<Debate>('POST', `/debates/${debateId}/arguing`),
	standing: (debateId: string) => request<Standing>('GET', `/debates/${debateId}/standing`),
	whatIf: (debateId: string, statement: string, o: { semantics?: Semantics; profile?: string; max?: number } = {}) => {
		const p = new URLSearchParams({ statement });
		if (o.semantics) p.set('semantics', o.semantics);
		if (o.profile) p.set('value_profile_id', o.profile);
		if (o.max) p.set('max_changes', String(o.max));
		return request<WhatIf>('GET', `/debates/${debateId}/what-if?${p}`);
	},
	discover: (order: 'value' | 'recent' = 'value', kind?: DiscoveryKind, limit = 40, language?: string) =>
		request<DiscoveryItem[]>('GET', `/discover?order=${order}&limit=${limit}${kind ? `&kind=${kind}` : ''}${language ? `&language=${language}` : ''}`),
	userProfile: (handle: string) => request<UserProfile>('GET', `/users/${encodeURIComponent(handle)}/profile`),
	integritySignals: (days = 14) => request<IntegritySignal[]>('GET', `/moderation/signals?days=${days}`),
	dismissSignal: (key: string, reason: string) => request<void>('POST', `/moderation/signals/${encodeURIComponent(key)}/dismiss`, { reason }),
	search: (q: string, limit = 20) => request<SearchResults>('GET', `/search?q=${encodeURIComponent(q)}&limit=${limit}`),
	myGroups: () => request<Group[]>('GET', '/groups'),
	createGroup: (b: { name: string; description?: string }) => request<Group>('POST', '/groups', b),
	joinGroup: (code: string) => request<Group>('POST', '/groups/join', { code }),
	group: (id: string) => request<GroupDetail>('GET', `/groups/${id}`),
	rotateInvite: (id: string) => request<Group>('POST', `/groups/${id}/invite`),
	setMemberRole: (id: string, userId: string, role: GroupRole) => request<void>('POST', `/groups/${id}/members/${userId}`, { role }),
	removeMember: (id: string, userId: string) => request<void>('DELETE', `/groups/${id}/members/${userId}`),
	platformMetrics: () => request<PlatformMetrics>('GET', '/admin/metrics'),
	getDebate: (id: string) => request<Debate>('GET', `/debates/${id}`),
	feed: (id: string, cursor = '') => request<Feed>('GET', `/debates/${id}/feed${cursor && `?cursor=${encodeURIComponent(cursor)}`}`),
	/** The whole debate, to be read. The questions that nobody answered are only counted. */
	graph: (id: string) => request<Graph>('GET', `/debates/${id}/graph?max_nodes=20000&unanswered_questions=false`),
	summary: (id: string) => request<DebateSummary>('GET', `/debates/${id}/summary`),
	/** Of a concluded debate, the one it was concluded on; `number` for an earlier one. */
	synthesis: (id: string, number?: number) => request<Synthesis>('GET', `/debates/${id}/synthesis${number ? `?number=${number}` : ''}`),
	/** `hash`: of the synthesis that was read. */
	conclude: (id: string, hash: string) => request<{ number: number }>('POST', `/debates/${id}/conclusions`, { snapshot_hash: hash }),
	reopen: (id: string, reason: string) => request<void>('POST', `/debates/${id}/reopening`, { reason }),
	statements: (id: string) => request<Statement[]>('GET', `/debates/${id}/statements`),
	criticalQuestions: (id: string) => request<CriticalQuestion[]>('GET', `/debates/${id}/critical-questions`),
	llmProposals: (id: string) => request<LlmProposal[]>('GET', `/debates/${id}/llm-proposals`),
	reviewLlmProposal: (id: string, proposal: string, b: { accept: boolean; text?: string }) =>
		request<{ statement_id?: string }>('POST', `/debates/${id}/llm-proposals/${proposal}/review`, b),
	llmKeys: () => request<LlmKey[]>('GET', '/users/me/llm-keys'),
	/** The secret is given this once. */
	createLlmKey: (model: string) => request<{ key: LlmKey; secret: string }>('POST', '/users/me/llm-keys', { model }, false),
	/** In the background: no button waits for it. */
	connectors: () => send<LlmConnector[]>('GET', '/users/me/llm-connectors'),
	linkConnector: (name: string, key_hash: string) => request<LlmConnector>('POST', '/users/me/llm-connectors', { name, key_hash }),
	unlinkConnector: (id: string) => request<void>('DELETE', `/users/me/llm-connectors/${id}`),
	revokeLlmKey: (id: string) => request<void>('DELETE', `/users/me/llm-keys/${id}`),
	/** In the background: reading a debate does not wait for it. */
	hints: (id: string) => send<ArgumentHint[]>('GET', `/debates/${id}/argument-hints`),
	/** Empty while none of the claims of the debate has a step. */
	theses: (id: string) => request<Thesis[]>('GET', `/debates/${id}/theses`),
	exchanges: (id: string) => request<Exchange[]>('GET', `/debates/${id}/exchanges`),
	/** The secret is given this once. */
	startExchange: (id: string, b: { model: string; answer?: string; max_turns: number; camps?: boolean; opens_questions?: boolean; defend?: 'FOR' | 'AGAINST' | 'CAMP' }) =>
		request<{ exchange: Exchange; secret: string }>('POST', `/debates/${id}/exchanges`, b, false),
	/** Has the open connector of the reader run it. */
	runExchange: (id: string, exchange: string) => request<void>('POST', `/debates/${id}/exchanges/${exchange}/run`),
	/** The secret comes when the exchange was over: it goes on with that one. */
	joinExchange: (id: string, exchange: string, b: ({ proposed: number } | { camp: { name: string; text: string } }) & { defend?: boolean }) =>
		request<{ exchange: Exchange; secret?: string }>('POST', `/debates/${id}/exchanges/${exchange}/camps`, b, false),
	/** The reader speaks for a side of it instead of an agent. */
	takeSeat: (id: string, exchange: string, side: string) => request<Exchange>('POST', `/debates/${id}/exchanges/${exchange}/seat`, { side }),
	/** An agent speaks for it again. `side`: one that somebody else holds. */
	leaveSeat: (id: string, exchange: string, side?: string) => request<Exchange>('DELETE', `/debates/${id}/exchanges/${exchange}/seat${side ? `?side=${encodeURIComponent(side)}` : ''}`),
	personTurn: (id: string, exchange: string) => request<PersonTurn>('GET', `/debates/${id}/exchanges/${exchange}/turn`),
	/** All of it is published, or nothing: the error tells which message was refused. */
	endPersonTurn: (id: string, exchange: string, b: { number: number; messages: TurnMessage[]; granted: string[]; stances: { issue: string; holds: boolean; reason?: string }[]; facts: { check: string; accepts: boolean; text: string }[]; note?: string; leave: boolean }) =>
		request<Exchange>('POST', `/debates/${id}/exchanges/${exchange}/turn`, b),
	watches: (id: string) => request<PageWatches>('GET', `/debates/${id}/watches`),
	readPagesAgain: (id: string) => request<PageWatches>('POST', `/debates/${id}/watches/readings`),
	addPageReading: (id: string, fact: string, r: { outcome: PageReading['outcome']; finding: string; url: string }) => request<PageWatches>('POST', `/debates/${id}/watches/${fact}/readings`, r),
	setFactUse: (id: string, fact: string, claim: string, used: boolean) => request<PageWatches>('PUT', `/debates/${id}/watches/${fact}/claims/${claim}`, { used }),
	ruleOnFact: (id: string, fact: string, holds: boolean, note: string) => request<PageWatches>('POST', `/debates/${id}/watches/${fact}/rulings`, { holds, note }),
	followPages: (id: string, monthly: boolean) => request<PageWatches>('PUT', `/debates/${id}/watches/plan`, { monthly }),
	contestStartingFact: (id: string, fact: string, text: string) => request<void>('POST', `/debates/${id}/situation/${fact}/contest`, { text }),
	contestCheck: (id: string, check: string, text: string) => request<void>('POST', `/debates/${id}/checks/${check}/contest`, { text }),
	stopExchange: (id: string, exchange: string) => request<void>('POST', `/debates/${id}/exchanges/${exchange}/stop`),
	subQuestions: (id: string) => request<SubQuestions>('GET', `/debates/${id}/subquestions`),
	/** Its agents start with startExchange, like those of any debate. */
	openSubQuestion: (id: string, b: { question: string; proposed?: string; camps?: string[] }) => request<Debate>('POST', `/debates/${id}/subquestions`, b),
	dismissSubQuestion: (id: string, question: string) => request<void>('POST', `/debates/${id}/subquestions/${question}/dismiss`),
	/** The exchange goes on, with that secret, until its summary took up the sub-questions. */
	updateSummary: (id: string, exchange: string) => request<{ exchange: Exchange; secret: string }>('POST', `/debates/${id}/exchanges/${exchange}/update`, undefined, false),
	/** The debates that this one can be compared with, the closest questions first. */
	comparable: (id: string) => request<ComparableDebate[]>('GET', `/debates/${id}/comparisons`),
	comparison: (id: string, other: string) => request<ComparisonView>('GET', `/debates/${id}/comparisons/${other}`),
	/** The secret is given this once. */
	startComparison: (debates: string[], model: string) => request<{ id: string; secret: string }>('POST', '/comparisons', { debates, model }, false),
	runComparison: (id: string) => request<void>('POST', `/comparisons/${id}/run`),
	/** Without `same`, what the agent found counts again. */
	judgeMatch: (id: string, number: number, same?: boolean) => request<void>('PUT', `/comparisons/${id}/matches/${number}`, { same }),
	/** What agents recommend to get out of a debate that they had, and the search in progress. */
	resolution: (id: string) => request<ResolutionView>('GET', `/debates/${id}/resolutions`),
	/** The secret is given this once. `defend`: the side that the reader speaks for. */
	startResolution: (id: string, b: { model: string; defend?: string }) => request<{ id: string; secret: string }>('POST', `/debates/${id}/resolutions`, b, false),
	runResolution: (id: string, resolution: string) => request<void>('POST', `/debates/${id}/resolutions/${resolution}/run`),
	stopResolution: (id: string, resolution: string) => request<void>('POST', `/debates/${id}/resolutions/${resolution}/stop`),
	/** With nothing in `content`, the turn is passed. */
	endResolutionTurn: (id: string, resolution: string, b: { number: number; content: ResolutionContent }) => request<void>('POST', `/debates/${id}/resolutions/${resolution}/turn`, b),
	leaveResolution: (id: string, resolution: string) => request<void>('DELETE', `/debates/${id}/resolutions/${resolution}/seat`),
	deductions: (id: string) => request<Deduction[]>('GET', `/debates/${id}/deductions`),
	reviewDeduction: (id: string, b: { key: string; accept: boolean; text?: string }) =>
		request<{ statement_id?: string; inference_id?: string }>('POST', `/debates/${id}/deductions/review`, b),
	vocabulary: (id: string) => request<VocabularyTerm[]>('GET', `/debates/${id}/vocabulary`),
	vocabularyGraph: (debateId?: string) =>
		request<VocabularyGraph>('GET', `/vocabulary/graph${debateId ? `?debate_id=${debateId}` : ''}`),
	vocabularyOrigin: (key: string) => request<VocabularyDefinition[]>('GET', `/vocabulary/origin?key=${encodeURIComponent(key)}`),
	addVocabulary: (id: string, b: { label: string; relation: VocabularyRelation; target?: string; place?: boolean }) =>
		request<VocabularyTerm>('POST', `/debates/${id}/vocabulary`, b),
	removeVocabulary: (id: string, labelId: string) => request<void>('DELETE', `/debates/${id}/vocabulary/${labelId}`),
	ideas: () => request<IdeaMap>('GET', '/ideas'),
	idea: (id: string) => request<IdeaPage>('GET', `/ideas/${id}`),
	openIdea: (name: string) => request<{ id: string }>('POST', '/ideas', { name }),
	/** Without text, the definition is that of the dictionary, if it has one. */
	defineIdea: (id: string, definition: string) => request<void>('PUT', `/ideas/${id}`, { definition }),
	closeIdea: (id: string) => request<void>('DELETE', `/ideas/${id}`),
	nameIdea: (id: string, name: string) => request<{ id: string }>('POST', `/ideas/${id}/names`, { name }),
	removeIdeaName: (id: string, name: string) => request<void>('DELETE', `/ideas/${id}/names/${name}`),
	dismissExpression: (name: string) => request<{ id: string }>('POST', '/dismissed-expressions', { name }),
	proposeExpressionAgain: (id: string) => request<void>('DELETE', `/dismissed-expressions/${id}`),
	tasks: (id: string) => request<ResearchTask[]>('GET', `/debates/${id}/tasks`),

	/** `to`: the post it answers, or one claim. */
	contribute: (id: string, text: string, language: string, consent: boolean, to?: { contribution_id?: string; statement_id?: string }) =>
		request<ContributionAccepted>('POST', `/debates/${id}/contributions`, { text, language, extraction_consent: consent, reply_to: to }),
	editContribution: (id: string, b: { text: string; language: string; extraction_consent: boolean }) => request<ContributionAccepted>('PUT', `/contributions/${id}`, b),
	/** What it said, oldest first, and says now. */
	contributionVersions: (id: string) => request<ContributionVersion[]>('GET', `/contributions/${id}/versions`),
	job: (id: string) => request<Job>('GET', `/jobs/${id}`),
	suggestions: (contributionId: string) => request<Suggestion[]>('GET', `/contributions/${contributionId}/suggestions`),
	publishBreakdown: (contributionId: string, b: BreakdownReview) => request<BreakdownResult>('POST', `/contributions/${contributionId}/breakdown`, b),

	createStatement: (debateId: string, b: { text: string; kind: StatementKind; language: string }) =>
		request<Statement>('POST', `/debates/${debateId}/statements`, b),
	statement: (id: string) => request<StatementDetail>('GET', `/statements/${id}`),
	reviseStatement: (id: string, b: { text?: string; kind?: StatementKind; status?: string; reason: string }) =>
		request<Statement>('POST', `/statements/${id}/revisions`, b),
	/** What a publication is, from its DOI. */
	findSource: (uri: string) => request<SourceFound>('POST', '/analysis/source', { uri }, false),
	attachSource: (id: string, b: { source: SourceCreate; role: string; locator?: Record<string, unknown>; independence_group?: string }) =>
		request<SourceLink>('POST', `/statements/${id}/sources`, b),

	createInference: (debateId: string, b: { scheme: string; premise_ids: string[]; conclusion_id: string; value_ids?: string[] }) =>
		request<Inference>('POST', `/debates/${debateId}/inferences`, b),
	/** A refusal says why. */
	reviewInference: (id: string, decision: 'VALIDATE' | 'REJECT', reason?: string) => request<Inference>('POST', `/inferences/${id}/review`, { decision, reason }),
	setPremiseScheme: (inference: string, statement: string, scheme: string) => request<void>('POST', `/inferences/${inference}/premises/${statement}`, { scheme }),
	createConflict: (b: { debate_id: string; kind: ConflictKind; source_statement_id?: string; source_inference_id?: string; target_statement_id?: string; target_inference_id?: string; rationale?: string; critical_question_id?: string; objection_type?: ObjectionType }) =>
		request<Conflict>('POST', '/conflicts', b),
	reviewConflict: (id: string, decision: 'VALIDATE' | 'REJECT', reason?: string) => request<Conflict>('POST', `/conflicts/${id}/review`, { decision, reason }),
	/** What an objection does. `reason`: needed from anybody but its author. */
	sayObjectionType: (id: string, type: ObjectionType, reason?: string) => request<void>('POST', `/conflicts/${id}/type`, { type, reason }),
	/** For the author of a refused argument or objection: asks for somebody else's opinion. */
	contestReview: (kind: 'inferences' | 'conflicts', id: string, text: string) => request<void>('POST', `/${kind}/${id}/appeal`, { text }),
	/** For its author: takes a post, a claim, an argument or an objection out of the debate. */
	withdraw: (kind: Withdrawable, id: string) => request<void>('PUT', `/${kind}/${id}/withdrawal`),
	putBack: (kind: Withdrawable, id: string) => request<void>('DELETE', `/${kind}/${id}/withdrawal`),
	/** What the caller accepts: nobody else can read it. */
	acceptances: () => request<AcceptedInDebate[]>('GET', '/users/me/acceptances'),
	accept: (kind: 'statements' | 'inferences', id: string) => request<void>('PUT', `/${kind}/${id}/acceptance`),
	/** A claim takes with it the accepted arguments it has a part in. */
	unaccept: (kind: 'statements' | 'inferences', id: string) => request<void>('DELETE', `/${kind}/${id}/acceptance`),
	/** What the caller accepts in a debate, as a whole. */
	position: (debateId: string) => request<Position>('GET', `/debates/${debateId}/position`),
	/** Where the caller stands in a debate, from what they answered about its points: nobody else can read it. */
	ownView: (debateId: string) => request<OwnView>('GET', `/debates/${debateId}/own-view`),
	setOwnView: (debateId: string, c: OwnChoices) => request<OwnView>('PUT', `/debates/${debateId}/own-view`, c),
	eraseOwnView: (debateId: string) => request<void>('DELETE', `/debates/${debateId}/own-view`),
	/** The side that the caller shows on their posts in a debate. */
	mySide: (debateId: string) => request<MySide>('GET', `/debates/${debateId}/side`),
	setMySide: (debateId: string, c: SideChoice) => request<MySide>('PUT', `/debates/${debateId}/side`, c),
	hideMySide: (debateId: string) => request<void>('DELETE', `/debates/${debateId}/side`),
	/** The debate point by point, with the views that each opposes and what is new for the caller. */
	points: (debateId: string) => request<DebatePoints>('GET', `/debates/${debateId}/points`),
	inOrder: (debateId: string) => request<InOrder[]>('GET', `/debates/${debateId}/in-order`),
	/** The caller comes to a debate, or has read what was new. Nobody else knows. */
	visit: (debateId: string, read = false) => request<void>('PUT', `/debates/${debateId}/visit`, { read }),
	chooseView: (debateId: string, point: string, view?: string) => request<void>('PUT', `/debates/${debateId}/points/${point}/choice`, { view }),
	addView: (debateId: string, point: string, text: string, reason?: string) =>
		request<{ contribution_id: string; view: string }>('POST', `/debates/${debateId}/points/${point}/views`, { text, reason: reason || undefined }),
	postOnPoint: (debateId: string, point: string, text: string, place: PointPlace) =>
		request<{ contribution_id: string }>('POST', `/debates/${debateId}/points/${point}/posts`, { text, place }),
	placePost: (contribution: string, place: PointPlace) => request<void>('PUT', `/contributions/${contribution}/place`, place),
	/** The groups that people show in a debate, against what the caller accepts. */
	shownSets: (debateId: string) => request<ShownSet[]>('GET', `/debates/${debateId}/shown-sets`),
	/** Holding together both sides of an objection. */
	reconcile: (conflict: string, on: boolean) => request<void>(on ? 'PUT' : 'DELETE', `/users/me/reconciliations/${conflict}`),
	nameClaims: (debate_id: string, name: string, claims: string[]) => request<{ id: string }>('POST', '/users/me/claim-sets', { debate_id, name, claims }),
	changeClaimSet: (id: string, b: { name?: string; claims?: string[]; shown?: boolean }) => request<void>('PUT', `/users/me/claim-sets/${id}`, b),
	deleteClaimSet: (id: string) => request<void>('DELETE', `/users/me/claim-sets/${id}`),
	answerQuestion: (id: string, b: { mode: 'ANSWER' | 'CONCEDE'; answer?: { text: string; kind: StatementKind; language: string; occurrence?: { contribution_id: string; start: number; end: number } } }) =>
		request<CriticalQuestion>('POST', `/critical-questions/${id}/answers`, b),
	assessAnswer: (id: string, verdict: Verdict, note?: string) =>
		request<CriticalQuestion>('POST', `/critical-questions/${id}/assessments`, { verdict, note }),
	createTask: (b: { debate_id: string; title: string; closure_criteria: string; critical_question_id?: string }) =>
		request<ResearchTask>('POST', '/tasks', b),
	/** `note`: what was found, or why the research is given up. */
	endTask: (id: string, status: 'DONE' | 'ABANDONED', note: string) => request<void>('PUT', `/tasks/${id}/outcome`, { status, note }),
	resumeTask: (id: string) => request<void>('DELETE', `/tasks/${id}/outcome`),

	evaluate: (debateId: string, semantics: Semantics, value_profile_id?: string) =>
		request<{ evaluation_id: string; job_id: string }>('POST', '/evaluations', { debate_id: debateId, semantics, value_profile_id }),
	evaluation: (id: string) => request<Evaluation>('GET', `/evaluations/${id}`),
	schemes: () => request<{ version: string; schemes: Scheme[] }>('GET', '/schemes'),
	values: () => request<Value[]>('GET', '/values'),
	valueProfiles: () => request<ValueProfile[]>('GET', '/value-profiles'),
	crucialQuestions: (debateId: string) => request<CrucialQuestion[]>('GET', `/debates/${debateId}/crucial-questions`),

	notifications: () => request<NotificationList>('GET', '/notifications'),
	markNotificationsRead: (ids?: string[]) => request<null>('POST', '/notifications/read', ids ? { ids } : {}),

	report: (b: { target_type: 'contribution' | 'statement' | 'conflict' | 'claim_set' | 'user'; target_id: string; reason: ReportReason; details?: string }) =>
		request<{ id: string }>('POST', '/reports', b),
	moderationReports: (status: 'OPEN' | 'ACTIONED' | 'DISMISSED' | 'ALL' = 'OPEN') =>
		request<ModerationReportView[]>('GET', `/moderation/reports?status=${status}`),
	actOnReport: (reportId: string, action: ModerationActionKind, reason: string) =>
		request<ModerationAction>('POST', `/moderation/reports/${reportId}/actions`, { action, reason }),
	debatesSetAside: () => request<DebateSetAside[]>('GET', '/moderation/debates'),
	moderateDebate: (id: string, action: DebateAction, reason: string) => request<ModerationAction>('POST', `/debates/${id}/moderation`, { action, reason }),
	moderationActions: (appeals = false) => request<ModerationAction[]>('GET', `/moderation/actions?appeals=${appeals}`),
	moderationAction: (id: string) => request<ModerationAction>('GET', `/moderation/actions/${id}`),
	appeal: (id: string, text: string) => request<ModerationAction>('POST', `/moderation/actions/${id}/appeal`, { text }),
	decideAppeal: (id: string, decision: 'UPHOLD' | 'REVERSE', reason: string) =>
		request<ModerationAction>('POST', `/moderation/actions/${id}/decision`, { decision, reason }),
	setRole: (handle: string, role: 'PARTICIPANT' | 'REVIEWER' | 'MODERATOR' | 'ADMIN') => request<User>('POST', '/admin/roles', { handle, role }),
	createValueProfile: (b: { name: string; priorities: string[]; is_public?: boolean }) => request<ValueProfile>('POST', '/value-profiles', b)
};

/** Polls a job until it reaches a terminal state. */
export async function waitForJob(id: string, onUpdate?: (j: Job) => void, timeoutMs = 60_000): Promise<Job> {
	const start = Date.now();
	for (;;) {
		const j = await api.job(id);
		onUpdate?.(j);
		if (j.status === 'SUCCEEDED' || j.status === 'DEAD') return j;
		if (Date.now() - start > timeoutMs) return j;
		await new Promise((r) => setTimeout(r, 700));
	}
}

/** Nobody can read it, or not the one who asks. */
export const isGone = (e: unknown) => e instanceof HttpError && e.status === 404;

export function errorMessage(e: unknown): string {
	if (e instanceof HttpError) {
		const code = e.body?.code ?? String(e.status);
		return tOr(`err.${code}`, t('err.other', { message: e.body?.message || code }), { message: e.body?.message ?? '' });
	}
	return e instanceof Error ? e.message : String(e);
}

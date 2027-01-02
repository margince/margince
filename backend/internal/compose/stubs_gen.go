// Code generated from internal/contracts/api_gen.go ServerInterface; DO NOT EDIT.
// Regenerate: make gen (tools/gen-stubs).

package compose

import (
	nethttp "net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	accessapi "github.com/margince/margince/backend/internal/contracts/access"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	agentsapi "github.com/margince/margince/backend/internal/contracts/agents"
	aiapi "github.com/margince/margince/backend/internal/contracts/ai"
	approvalsapi "github.com/margince/margince/backend/internal/contracts/approvals"
	assignmentsapi "github.com/margince/margince/backend/internal/contracts/assignments"
	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	automationsapi "github.com/margince/margince/backend/internal/contracts/automations"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	bulkapi "github.com/margince/margince/backend/internal/contracts/bulk"
	captureapi "github.com/margince/margince/backend/internal/contracts/capture"
	commissionsapi "github.com/margince/margince/backend/internal/contracts/commissions"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	communicationapi "github.com/margince/margince/backend/internal/contracts/communication"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	customfieldsapi "github.com/margince/margince/backend/internal/contracts/customfields"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	extensionsapi "github.com/margince/margince/backend/internal/contracts/extensions"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	importapi "github.com/margince/margince/backend/internal/contracts/import"
	integrationsapi "github.com/margince/margince/backend/internal/contracts/integrations"
	knowledgeapi "github.com/margince/margince/backend/internal/contracts/knowledge"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	linksapi "github.com/margince/margince/backend/internal/contracts/links"
	listsapi "github.com/margince/margince/backend/internal/contracts/lists"
	noticesapi "github.com/margince/margince/backend/internal/contracts/notices"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	partnersapi "github.com/margince/margince/backend/internal/contracts/partners"
	pipelinesapi "github.com/margince/margince/backend/internal/contracts/pipelines"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	ratesapi "github.com/margince/margince/backend/internal/contracts/rates"
	relationshipsapi "github.com/margince/margince/backend/internal/contracts/relationships"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	searchapi "github.com/margince/margince/backend/internal/contracts/search"
	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	tagsapi "github.com/margince/margince/backend/internal/contracts/tags"
	viewsapi "github.com/margince/margince/backend/internal/contracts/views"
	voiceapi "github.com/margince/margince/backend/internal/contracts/voice"
	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	webhooksapi "github.com/margince/margince/backend/internal/contracts/webhooks"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// stubs answers every crmcontracts.ServerInterface operation with an explicit
// 501: one stub per operation the contract declares.
//
// NOTHING EMBEDS IT. Server (server.go) implements the interface itself across
// its module handler embeds and carries its own compile-time assertion, so an
// operation with no real handler fails that assertion at build time — no
// request ever reaches a stub below.
type stubs struct{}

var _ crmcontracts.ServerInterface = stubs{}

func (stubs) ListAcquisitionSources(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAcquisitionSources")
}

func (stubs) CreateAcquisitionSource(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.CreateAcquisitionSourceParams) {
	httperr.NotImplemented(w, r, "CreateAcquisitionSource")
}

func (stubs) UpdateAcquisitionSource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.UpdateAcquisitionSourceParams) {
	httperr.NotImplemented(w, r, "UpdateAcquisitionSource")
}

func (stubs) ListActivities(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListActivitiesParams) {
	httperr.NotImplemented(w, r, "ListActivities")
}

func (stubs) LogActivity(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.LogActivityParams) {
	httperr.NotImplemented(w, r, "LogActivity")
}

func (stubs) GetActivityDealFiling(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.GetActivityDealFilingParams) {
	httperr.NotImplemented(w, r, "GetActivityDealFiling")
}

func (stubs) GetFollowUpSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetFollowUpSettings")
}

func (stubs) UpdateFollowUpSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateFollowUpSettings")
}

func (stubs) ListLatestInbound(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListLatestInboundParams) {
	httperr.NotImplemented(w, r, "ListLatestInbound")
}

func (stubs) RelinkActivities(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.RelinkActivitiesParams) {
	httperr.NotImplemented(w, r, "RelinkActivities")
}

func (stubs) RelinkThread(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.RelinkThreadParams) {
	httperr.NotImplemented(w, r, "RelinkThread")
}

func (stubs) SetThreadAudiences(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetThreadAudiences")
}

func (stubs) SetThreadAudience(w nethttp.ResponseWriter, r *nethttp.Request, threadKey string) {
	httperr.NotImplemented(w, r, "SetThreadAudience")
}

func (stubs) HideMailThread(w nethttp.ResponseWriter, r *nethttp.Request, threadKey string) {
	httperr.NotImplemented(w, r, "HideMailThread")
}

func (stubs) RestoreMailThread(w nethttp.ResponseWriter, r *nethttp.Request, threadKey string) {
	httperr.NotImplemented(w, r, "RestoreMailThread")
}

func (stubs) ArchiveActivity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.ArchiveActivityParams) {
	httperr.NotImplemented(w, r, "ArchiveActivity")
}

func (stubs) GetActivity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetActivity")
}

func (stubs) UpdateActivity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.UpdateActivityParams) {
	httperr.NotImplemented(w, r, "UpdateActivity")
}

func (stubs) SetActivityAudience(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.SetActivityAudienceParams) {
	httperr.NotImplemented(w, r, "SetActivityAudience")
}

func (stubs) AnswerCalendarInvitation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AnswerCalendarInvitation")
}

func (stubs) GetChatSummarySource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetChatSummarySource")
}

func (stubs) DeclineActivityDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeclineActivityDeal")
}

func (stubs) SetActivityDealRelevance(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetActivityDealRelevance")
}

func (stubs) ClearActivityDisposition(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.ClearActivityDispositionParams) {
	httperr.NotImplemented(w, r, "ClearActivityDisposition")
}

func (stubs) SetActivityDisposition(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetActivityDisposition")
}

func (stubs) DraftEmail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftEmail")
}

func (stubs) GetEmailPresentation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.GetEmailPresentationParams) {
	httperr.NotImplemented(w, r, "GetEmailPresentation")
}

func (stubs) AssignWebsiteInquiry(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.AssignWebsiteInquiryParams) {
	httperr.NotImplemented(w, r, "AssignWebsiteInquiry")
}

func (stubs) PreviewWebsiteInquiryAssignment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewWebsiteInquiryAssignment")
}

func (stubs) SetMailAttention(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetMailAttention")
}

func (stubs) WithdrawMailShareRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawMailShareRequest")
}

func (stubs) RequestMailShare(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.RequestMailShareParams) {
	httperr.NotImplemented(w, r, "RequestMailShare")
}

func (stubs) GetMeetingBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.GetMeetingBriefParams) {
	httperr.NotImplemented(w, r, "GetMeetingBrief")
}

func (stubs) ReadActivityPipelineTrace(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReadActivityPipelineTrace")
}

func (stubs) GetActivityProjectFiling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetActivityProjectFiling")
}

func (stubs) UndoActivityProjectFiling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UndoActivityProjectFiling")
}

func (stubs) RenderActivityForReader(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RenderActivityForReader")
}

func (stubs) RelinkActivity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.RelinkActivityParams) {
	httperr.NotImplemented(w, r, "RelinkActivity")
}

func (stubs) ClaimTaskReminderDelivery(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ClaimTaskReminderDelivery")
}

func (stubs) GetReplyRecipient(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetReplyRecipient")
}

func (stubs) RetryHandSentDelivery(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetryHandSentDelivery")
}

func (stubs) SendEmail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.SendEmailParams) {
	httperr.NotImplemented(w, r, "SendEmail")
}

func (stubs) PreviewSendAuthorization(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewSendAuthorization")
}

func (stubs) SendMessage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.SendMessageParams) {
	httperr.NotImplemented(w, r, "SendMessage")
}

func (stubs) TakeTask(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.TakeTaskParams) {
	httperr.NotImplemented(w, r, "TakeTask")
}

func (stubs) GetTaskExplanation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetTaskExplanation")
}

func (stubs) ReadTranscriptForNextSteps(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReadTranscriptForNextSteps")
}

func (stubs) GetLatestTranscriptRead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.GetLatestTranscriptReadParams) {
	httperr.NotImplemented(w, r, "GetLatestTranscriptRead")
}

func (stubs) GetTranscriptRead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, readId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetTranscriptRead")
}

func (stubs) ListActivityReviewTemplates(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListActivityReviewTemplates")
}

func (stubs) CreateActivityReviewTemplate(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.CreateActivityReviewTemplateParams) {
	httperr.NotImplemented(w, r, "CreateActivityReviewTemplate")
}

func (stubs) UpdateActivityReviewTemplate(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateActivityReviewTemplate")
}

func (stubs) GetAutomaticWorkHealth(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.GetAutomaticWorkHealthParams) {
	httperr.NotImplemented(w, r, "GetAutomaticWorkHealth")
}

func (stubs) GetCaptureHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetCaptureHealth")
}

func (stubs) ListDataTasks(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListDataTasks")
}

func (stubs) ControlDataTask(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ControlDataTask")
}

func (stubs) GetExtensionIngestHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetExtensionIngestHealth")
}

func (stubs) ActivateHomeRepair(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ActivateHomeRepair")
}

func (stubs) PreviewHomeRepair(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewHomeRepair")
}

func (stubs) GetJobHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetJobHealth")
}

func (stubs) GetJobHealthHistory(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.GetJobHealthHistoryParams) {
	httperr.NotImplemented(w, r, "GetJobHealthHistory")
}

func (stubs) PreviewMailDealRepair(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewMailDealRepair")
}

func (stubs) ActivateMailHide(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ActivateMailHide")
}

func (stubs) PreviewMailHide(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewMailHide")
}

func (stubs) GetRecoveryHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetRecoveryHealth")
}

func (stubs) PauseReportingSchedules(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PauseReportingSchedules")
}

func (stubs) ResetData(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ResetData")
}

func (stubs) GetSystemHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetSystemHealth")
}

func (stubs) GetVacuumRecommendations(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetVacuumRecommendations")
}

func (stubs) DownloadAgentSkillBundle(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DownloadAgentSkillBundle")
}

func (stubs) ListAgentTools(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAgentTools")
}

func (stubs) DeleteAiModelRate(w nethttp.ResponseWriter, r *nethttp.Request, params ratesapi.DeleteAiModelRateParams) {
	httperr.NotImplemented(w, r, "DeleteAiModelRate")
}

func (stubs) ListAiModelRates(w nethttp.ResponseWriter, r *nethttp.Request, params ratesapi.ListAiModelRatesParams) {
	httperr.NotImplemented(w, r, "ListAiModelRates")
}

func (stubs) SetAiModelRate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetAiModelRate")
}

func (stubs) ProposeAiModelRateRefresh(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ProposeAiModelRateRefresh")
}

func (stubs) RefreshAiModelRates(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RefreshAiModelRates")
}

func (stubs) ListAgentUsageByUser(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAgentUsageByUser")
}

func (stubs) ListAvailableModels(w nethttp.ResponseWriter, r *nethttp.Request, provider string, params aiapi.ListAvailableModelsParams) {
	httperr.NotImplemented(w, r, "ListAvailableModels")
}

func (stubs) GetAiBudget(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiBudget")
}

func (stubs) ReplaceAiBudget(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReplaceAiBudget")
}

func (stubs) PreviewAiBudget(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewAiBudget")
}

func (stubs) GetAiCallStats(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.GetAiCallStatsParams) {
	httperr.NotImplemented(w, r, "GetAiCallStats")
}

func (stubs) GetAiTaskFlow(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.GetAiTaskFlowParams) {
	httperr.NotImplemented(w, r, "GetAiTaskFlow")
}

func (stubs) ListAiCalls(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.ListAiCallsParams) {
	httperr.NotImplemented(w, r, "ListAiCalls")
}

func (stubs) GetAiCall(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetAiCall")
}

func (stubs) RecordAIFeedback(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RecordAIFeedback")
}

func (stubs) GetAiHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiHealth")
}

func (stubs) GetAiPriceSync(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiPriceSync")
}

func (stubs) ReplaceAiPriceSync(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReplaceAiPriceSync")
}

func (stubs) GetAiProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiProfile")
}

func (stubs) GetAiProviderHealth(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiProviderHealth")
}

func (stubs) ListAiProviderKeys(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAiProviderKeys")
}

func (stubs) DeleteAiProviderKey(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "DeleteAiProviderKey")
}

func (stubs) SetAiProviderKey(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "SetAiProviderKey")
}

func (stubs) TestAiProviderKey(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "TestAiProviderKey")
}

func (stubs) ListProviderLocations(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "ListProviderLocations")
}

func (stubs) SetAiProviderSettings(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "SetAiProviderSettings")
}

func (stubs) GetAiRouting(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiRouting")
}

func (stubs) ReplaceAiRouting(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReplaceAiRouting")
}

func (stubs) PreviewAiRouting(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewAiRouting")
}

func (stubs) GetAiRoutingSchema(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiRoutingSchema")
}

func (stubs) GetAiStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiStatus")
}

func (stubs) GetAiTaskInstruction(w nethttp.ResponseWriter, r *nethttp.Request, task string) {
	httperr.NotImplemented(w, r, "GetAiTaskInstruction")
}

func (stubs) SaveAiTaskInstruction(w nethttp.ResponseWriter, r *nethttp.Request, task string) {
	httperr.NotImplemented(w, r, "SaveAiTaskInstruction")
}

func (stubs) GetAiTaskOverrides(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiTaskOverrides")
}

func (stubs) ReplaceAiTaskOverrides(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReplaceAiTaskOverrides")
}

func (stubs) PreviewAiTaskOverrides(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewAiTaskOverrides")
}

func (stubs) GetAiTeamRules(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAiTeamRules")
}

func (stubs) ReplaceAiTeamRules(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReplaceAiTeamRules")
}

func (stubs) GetAiUsage(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.GetAiUsageParams) {
	httperr.NotImplemented(w, r, "GetAiUsage")
}

func (stubs) GetAiUsageSummary(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.GetAiUsageSummaryParams) {
	httperr.NotImplemented(w, r, "GetAiUsageSummary")
}

func (stubs) GetAccountCoverage(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetAccountCoverageParams) {
	httperr.NotImplemented(w, r, "GetAccountCoverage")
}

func (stubs) AssessSalesReview(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AssessSalesReview")
}

func (stubs) GetAnalyticsContext(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAnalyticsContext")
}

func (stubs) GetDataCoverage(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetDataCoverageParams) {
	httperr.NotImplemented(w, r, "GetDataCoverage")
}

func (stubs) ListSalesDecisions(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSalesDecisionsParams) {
	httperr.NotImplemented(w, r, "ListSalesDecisions")
}

func (stubs) RecordSalesDecision(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.RecordSalesDecisionParams) {
	httperr.NotImplemented(w, r, "RecordSalesDecision")
}

func (stubs) RecordSalesDecisionOutcome(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RecordSalesDecisionOutcome")
}

func (stubs) CompareReportingEditions(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.CompareReportingEditionsParams) {
	httperr.NotImplemented(w, r, "CompareReportingEditions")
}

func (stubs) GetReportingEdition(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetReportingEdition")
}

func (stubs) GetReportingEditionEvidence(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.GetReportingEditionEvidenceParams) {
	httperr.NotImplemented(w, r, "GetReportingEditionEvidence")
}

func (stubs) ExportReportingEdition(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ExportReportingEdition")
}

func (stubs) EvaluateReporting(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.EvaluateReportingParams) {
	httperr.NotImplemented(w, r, "EvaluateReporting")
}

func (stubs) ExportReportingEvaluation(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ExportReportingEvaluationParams) {
	httperr.NotImplemented(w, r, "ExportReportingEvaluation")
}

func (stubs) GetReportingEvidence(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetReportingEvidenceParams) {
	httperr.NotImplemented(w, r, "GetReportingEvidence")
}

func (stubs) GetReportingExecution(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetReportingExecution")
}

func (stubs) RetryReportingExecution(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetryReportingExecution")
}

func (stubs) ExplainAnalyticsCell(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ExplainAnalyticsCell")
}

func (stubs) GetReportingFramework(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetReportingFramework")
}

func (stubs) PublishReportingFramework(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.PublishReportingFrameworkParams) {
	httperr.NotImplemented(w, r, "PublishReportingFramework")
}

func (stubs) ListSalesInitiatives(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSalesInitiativesParams) {
	httperr.NotImplemented(w, r, "ListSalesInitiatives")
}

func (stubs) CreateSalesInitiative(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateSalesInitiative")
}

func (stubs) GetSalesInitiative(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetSalesInitiative")
}

func (stubs) UpdateSalesInitiative(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.UpdateSalesInitiativeParams) {
	httperr.NotImplemented(w, r, "UpdateSalesInitiative")
}

func (stubs) LaunchSalesInitiative(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.LaunchSalesInitiativeParams) {
	httperr.NotImplemented(w, r, "LaunchSalesInitiative")
}

func (stubs) ListSalesInitiativeMembers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.ListSalesInitiativeMembersParams) {
	httperr.NotImplemented(w, r, "ListSalesInitiativeMembers")
}

func (stubs) ReplaceSalesInitiativeMembers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReplaceSalesInitiativeMembers")
}

func (stubs) GetReportingMetrics(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetReportingMetrics")
}

func (stubs) GetSalesProgress(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetSalesProgressParams) {
	httperr.NotImplemented(w, r, "GetSalesProgress")
}

func (stubs) ListSalesProgressDeals(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSalesProgressDealsParams) {
	httperr.NotImplemented(w, r, "ListSalesProgressDeals")
}

func (stubs) SummarizeSalesProgress(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SummarizeSalesProgress")
}

func (stubs) RunAnalyticsQuery(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RunAnalyticsQuery")
}

func (stubs) ListReportingReports(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListReportingReportsParams) {
	httperr.NotImplemented(w, r, "ListReportingReports")
}

func (stubs) CreateReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.CreateReportingReportParams) {
	httperr.NotImplemented(w, r, "CreateReportingReport")
}

func (stubs) DescribeReportBlocks(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeReportBlocks")
}

func (stubs) RenderAnalyticsReport(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RenderAnalyticsReport")
}

func (stubs) DescribeReportVocabulary(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeReportVocabulary")
}

func (stubs) ArchiveReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveReportingReport")
}

func (stubs) GetReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetReportingReport")
}

func (stubs) UpdateReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.UpdateReportingReportParams) {
	httperr.NotImplemented(w, r, "UpdateReportingReport")
}

func (stubs) DiscardReportingReportDraft(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.DiscardReportingReportDraftParams) {
	httperr.NotImplemented(w, r, "DiscardReportingReportDraft")
}

func (stubs) SaveReportingReportDraft(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.SaveReportingReportDraftParams) {
	httperr.NotImplemented(w, r, "SaveReportingReportDraft")
}

func (stubs) PublishReportingReportDraft(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.PublishReportingReportDraftParams) {
	httperr.NotImplemented(w, r, "PublishReportingReportDraft")
}

func (stubs) ListReportingEditions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.ListReportingEditionsParams) {
	httperr.NotImplemented(w, r, "ListReportingEditions")
}

func (stubs) FreezeReportingEdition(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.FreezeReportingEditionParams) {
	httperr.NotImplemented(w, r, "FreezeReportingEdition")
}

func (stubs) EvaluateReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.EvaluateReportingReportParams) {
	httperr.NotImplemented(w, r, "EvaluateReportingReport")
}

func (stubs) ListReportingExecutions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.ListReportingExecutionsParams) {
	httperr.NotImplemented(w, r, "ListReportingExecutions")
}

func (stubs) AnswerReportingQuestionCard(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, cardId string, params reportsapi.AnswerReportingQuestionCardParams) {
	httperr.NotImplemented(w, r, "AnswerReportingQuestionCard")
}

func (stubs) ExplainReportingQuestionCard(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, cardId string, params reportsapi.ExplainReportingQuestionCardParams) {
	httperr.NotImplemented(w, r, "ExplainReportingQuestionCard")
}

func (stubs) PreviewReportingReportAsRole(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.PreviewReportingReportAsRoleParams) {
	httperr.NotImplemented(w, r, "PreviewReportingReportAsRole")
}

func (stubs) RestoreReportingReport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreReportingReport")
}

func (stubs) ListReportingReportRevisions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListReportingReportRevisions")
}

func (stubs) RestoreReportingReportRevision(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, revision int64, params reportsapi.RestoreReportingReportRevisionParams) {
	httperr.NotImplemented(w, r, "RestoreReportingReportRevision")
}

func (stubs) ListReportingSchedules(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListReportingSchedules")
}

func (stubs) CreateReportingSchedule(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CreateReportingSchedule")
}

func (stubs) ListReportRuns(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListReportRunsParams) {
	httperr.NotImplemented(w, r, "ListReportRuns")
}

func (stubs) GetReportRun(w nethttp.ResponseWriter, r *nethttp.Request, runId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetReportRun")
}

func (stubs) ExplainReportRunCell(w nethttp.ResponseWriter, r *nethttp.Request, runId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ExplainReportRunCell")
}

func (stubs) SearchReportEvidence(w nethttp.ResponseWriter, r *nethttp.Request, runId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "SearchReportEvidence")
}

func (stubs) GetSalesGoalYear(w nethttp.ResponseWriter, r *nethttp.Request, year int) {
	httperr.NotImplemented(w, r, "GetSalesGoalYear")
}

func (stubs) SetSalesGoalYear(w nethttp.ResponseWriter, r *nethttp.Request, year int) {
	httperr.NotImplemented(w, r, "SetSalesGoalYear")
}

func (stubs) ListSalesGoalSellers(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSalesGoalSellersParams) {
	httperr.NotImplemented(w, r, "ListSalesGoalSellers")
}

func (stubs) GetSalesGoalPlan(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int) {
	httperr.NotImplemented(w, r, "GetSalesGoalPlan")
}

func (stubs) DiscardSalesGoalDraft(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int, params reportsapi.DiscardSalesGoalDraftParams) {
	httperr.NotImplemented(w, r, "DiscardSalesGoalDraft")
}

func (stubs) SaveSalesGoalDraft(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int, params reportsapi.SaveSalesGoalDraftParams) {
	httperr.NotImplemented(w, r, "SaveSalesGoalDraft")
}

func (stubs) ProposeSalesGoalMonths(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int) {
	httperr.NotImplemented(w, r, "ProposeSalesGoalMonths")
}

func (stubs) PublishSalesGoalPlan(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int, params reportsapi.PublishSalesGoalPlanParams) {
	httperr.NotImplemented(w, r, "PublishSalesGoalPlan")
}

func (stubs) WithdrawSalesGoalPlan(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, year int, params reportsapi.WithdrawSalesGoalPlanParams) {
	httperr.NotImplemented(w, r, "WithdrawSalesGoalPlan")
}

func (stubs) UpdateReportingSchedule(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.UpdateReportingScheduleParams) {
	httperr.NotImplemented(w, r, "UpdateReportingSchedule")
}

func (stubs) GetAnalyticsSchema(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAnalyticsSchema")
}

func (stubs) GetSdrSummary(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetSdrSummaryParams) {
	httperr.NotImplemented(w, r, "GetSdrSummary")
}

func (stubs) ListSdrWaitingHandoffs(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSdrWaitingHandoffsParams) {
	httperr.NotImplemented(w, r, "ListSdrWaitingHandoffs")
}

func (stubs) ListSdrUpcomingMeetings(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListSdrUpcomingMeetingsParams) {
	httperr.NotImplemented(w, r, "ListSdrUpcomingMeetings")
}

func (stubs) GetSdrTeamReview(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetSdrTeamReviewParams) {
	httperr.NotImplemented(w, r, "GetSdrTeamReview")
}

func (stubs) ProposeReportSetup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ProposeReportSetup")
}

func (stubs) ListReportingTargets(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListReportingTargetsParams) {
	httperr.NotImplemented(w, r, "ListReportingTargets")
}

func (stubs) CreateReportingTarget(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateReportingTarget")
}

func (stubs) GetReportingTarget(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetReportingTarget")
}

func (stubs) UpdateReportingTarget(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params reportsapi.UpdateReportingTargetParams) {
	httperr.NotImplemented(w, r, "UpdateReportingTarget")
}

func (stubs) DescribeAnalyticsVocabulary(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeAnalyticsVocabulary")
}

func (stubs) ApproveApprovalBundle(w nethttp.ResponseWriter, r *nethttp.Request, bundleId commonapi.BundleId) {
	httperr.NotImplemented(w, r, "ApproveApprovalBundle")
}

func (stubs) RejectApprovalBundle(w nethttp.ResponseWriter, r *nethttp.Request, bundleId commonapi.BundleId) {
	httperr.NotImplemented(w, r, "RejectApprovalBundle")
}

func (stubs) ListApprovals(w nethttp.ResponseWriter, r *nethttp.Request, params approvalsapi.ListApprovalsParams) {
	httperr.NotImplemented(w, r, "ListApprovals")
}

func (stubs) CountPendingApprovals(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CountPendingApprovals")
}

func (stubs) GetApproval(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetApproval")
}

func (stubs) ApproveApproval(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params approvalsapi.ApproveApprovalParams) {
	httperr.NotImplemented(w, r, "ApproveApproval")
}

func (stubs) AcknowledgeApprovalFailure(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcknowledgeApprovalFailure")
}

func (stubs) RejectApproval(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RejectApproval")
}

func (stubs) ArchiveRecordAssignment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveRecordAssignment")
}

func (stubs) UpdateRecordAssignment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params assignmentsapi.UpdateRecordAssignmentParams) {
	httperr.NotImplemented(w, r, "UpdateRecordAssignment")
}

func (stubs) GetAssistantProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAssistantProfile")
}

func (stubs) ListAttachments(w nethttp.ResponseWriter, r *nethttp.Request, params attachmentsapi.ListAttachmentsParams) {
	httperr.NotImplemented(w, r, "ListAttachments")
}

func (stubs) UploadAttachment(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UploadAttachment")
}

func (stubs) AddAttachmentLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AddAttachmentLink")
}

func (stubs) PreviewAttachmentLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewAttachmentLink")
}

func (stubs) DeleteAttachment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteAttachment")
}

func (stubs) DownloadAttachment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DownloadAttachment")
}

func (stubs) DetachAttachmentFromContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DetachAttachmentFromContract")
}

func (stubs) FileAttachmentOnContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "FileAttachmentOnContract")
}

func (stubs) GetAttachmentExtraction(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params attachmentsapi.GetAttachmentExtractionParams) {
	httperr.NotImplemented(w, r, "GetAttachmentExtraction")
}

func (stubs) ReadAttachmentForFields(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReadAttachmentForFields")
}

func (stubs) AcceptAttachmentExtraction(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcceptAttachmentExtraction")
}

func (stubs) FileChatCapture(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "FileChatCapture")
}

func (stubs) GetAttachmentExtractionReading(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, extractionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetAttachmentExtractionReading")
}

func (stubs) UpdateAttachmentMetadata(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateAttachmentMetadata")
}

func (stubs) RequestAttachmentAccess(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RequestAttachmentAccess")
}

func (stubs) GetAttention(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAttention")
}

func (stubs) SendBouncedMessageAgain(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SendBouncedMessageAgain")
}

func (stubs) ListAuditLog(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListAuditLogParams) {
	httperr.NotImplemented(w, r, "ListAuditLog")
}

func (stubs) GetAuthCapabilities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAuthCapabilities")
}

func (stubs) ChangePassword(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ChangePassword")
}

func (stubs) ConfirmMemberMerge(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConfirmMemberMerge")
}

func (stubs) RequestPasswordReset(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RequestPasswordReset")
}

func (stubs) Login(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "Login")
}

func (stubs) Logout(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "Logout")
}

func (stubs) CompleteMfaChallenge(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CompleteMfaChallenge")
}

func (stubs) OidcSignInCallback(w nethttp.ResponseWriter, r *nethttp.Request, provider identityapi.OidcSignInCallbackParamsProvider, params identityapi.OidcSignInCallbackParams) {
	httperr.NotImplemented(w, r, "OidcSignInCallback")
}

func (stubs) StartOidcSignIn(w nethttp.ResponseWriter, r *nethttp.Request, provider identityapi.StartOidcSignInParamsProvider, params identityapi.StartOidcSignInParams) {
	httperr.NotImplemented(w, r, "StartOidcSignIn")
}

func (stubs) Reauthenticate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "Reauthenticate")
}

func (stubs) ResetPassword(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ResetPassword")
}

func (stubs) ListAutomations(w nethttp.ResponseWriter, r *nethttp.Request, params automationsapi.ListAutomationsParams) {
	httperr.NotImplemented(w, r, "ListAutomations")
}

func (stubs) CreateAutomation(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateAutomation")
}

func (stubs) ListAutomationCatalog(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAutomationCatalog")
}

func (stubs) RetryAutomationRun(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetryAutomationRun")
}

func (stubs) DeleteAutomation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteAutomation")
}

func (stubs) GetAutomation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetAutomation")
}

func (stubs) UpdateAutomation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params automationsapi.UpdateAutomationParams) {
	httperr.NotImplemented(w, r, "UpdateAutomation")
}

func (stubs) PreviewAutomation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewAutomation")
}

func (stubs) ListAutomationRuns(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params automationsapi.ListAutomationRunsParams) {
	httperr.NotImplemented(w, r, "ListAutomationRuns")
}

func (stubs) GetAutonomy(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAutonomy")
}

func (stubs) UpdateAutonomy(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateAutonomy")
}

func (stubs) UpdateAutoApplyInstallation(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateAutoApplyInstallation")
}

func (stubs) GetAvailability(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.GetAvailabilityParams) {
	httperr.NotImplemented(w, r, "GetAvailability")
}

func (stubs) BookMeeting(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.BookMeetingParams) {
	httperr.NotImplemented(w, r, "BookMeeting")
}

func (stubs) GetMorningBrief(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetMorningBriefParams) {
	httperr.NotImplemented(w, r, "GetMorningBrief")
}

func (stubs) GenerateMorningBrief(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GenerateMorningBrief")
}

func (stubs) AnnotateMorningBrief(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AnnotateMorningBrief")
}

func (stubs) MarkBriefItemActed(w nethttp.ResponseWriter, r *nethttp.Request, itemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "MarkBriefItemActed")
}

func (stubs) MarkBriefItemDismissed(w nethttp.ResponseWriter, r *nethttp.Request, itemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "MarkBriefItemDismissed")
}

func (stubs) SnoozeBriefItem(w nethttp.ResponseWriter, r *nethttp.Request, itemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "SnoozeBriefItem")
}

func (stubs) UnsnoozeBriefItem(w nethttp.ResponseWriter, r *nethttp.Request, itemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UnsnoozeBriefItem")
}

func (stubs) ExecuteBulkChange(w nethttp.ResponseWriter, r *nethttp.Request, params bulkapi.ExecuteBulkChangeParams) {
	httperr.NotImplemented(w, r, "ExecuteBulkChange")
}

func (stubs) PreviewBulkChange(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewBulkChange")
}

func (stubs) GetBulkChange(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetBulkChange")
}

func (stubs) UndoBulkChange(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params bulkapi.UndoBulkChangeParams) {
	httperr.NotImplemented(w, r, "UndoBulkChange")
}

func (stubs) PreviewBulkUndo(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "PreviewBulkUndo")
}

func (stubs) ListMyCaptureActivity(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListMyCaptureActivityParams) {
	httperr.NotImplemented(w, r, "ListMyCaptureActivity")
}

func (stubs) ListWorkspaceCaptureActivity(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListWorkspaceCaptureActivityParams) {
	httperr.NotImplemented(w, r, "ListWorkspaceCaptureActivity")
}

func (stubs) ListBlockedDomains(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListBlockedDomains")
}

func (stubs) SetBlockedDomain(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetBlockedDomain")
}

func (stubs) ReopenWithheldDomain(w nethttp.ResponseWriter, r *nethttp.Request, domain string) {
	httperr.NotImplemented(w, r, "ReopenWithheldDomain")
}

func (stubs) ListHeldChatRecaps(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListHeldChatRecaps")
}

func (stubs) ReleaseHeldChatRecap(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReleaseHeldChatRecap")
}

func (stubs) ListConsumerMailBaseline(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListConsumerMailBaselineParams) {
	httperr.NotImplemented(w, r, "ListConsumerMailBaseline")
}

func (stubs) ListConsumerMailDomains(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListConsumerMailDomains")
}

func (stubs) AddConsumerMailDomain(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AddConsumerMailDomain")
}

func (stubs) RemoveConsumerMailDomain(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RemoveConsumerMailDomain")
}

func (stubs) ListCaptureContactsAwaitingDecision(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListCaptureContactsAwaitingDecision")
}

func (stubs) ListCaptureCounterpartyHolds(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListCaptureCounterpartyHolds")
}

func (stubs) CreateCaptureCounterpartyHold(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateCaptureCounterpartyHold")
}

func (stubs) ShareCaptureCounterpartyHoldHistory(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ShareCaptureCounterpartyHoldHistory")
}

func (stubs) DeleteCaptureCounterpartyHold(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteCaptureCounterpartyHold")
}

func (stubs) ListDomainQuestions(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListDomainQuestionsParams) {
	httperr.NotImplemented(w, r, "ListDomainQuestions")
}

func (stubs) DiscardDomainQuestion(w nethttp.ResponseWriter, r *nethttp.Request, domain string) {
	httperr.NotImplemented(w, r, "DiscardDomainQuestion")
}

func (stubs) KeepDomainQuestion(w nethttp.ResponseWriter, r *nethttp.Request, domain string) {
	httperr.NotImplemented(w, r, "KeepDomainQuestion")
}

func (stubs) KeepDomainAsVendor(w nethttp.ResponseWriter, r *nethttp.Request, domain string) {
	httperr.NotImplemented(w, r, "KeepDomainAsVendor")
}

func (stubs) ListWorkspaceEmailDomains(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListWorkspaceEmailDomains")
}

func (stubs) CreateWorkspaceEmailDomain(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateWorkspaceEmailDomain")
}

func (stubs) DeleteWorkspaceEmailDomain(w nethttp.ResponseWriter, r *nethttp.Request, domain string) {
	httperr.NotImplemented(w, r, "DeleteWorkspaceEmailDomain")
}

func (stubs) ListCaptureExclusions(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListCaptureExclusions")
}

func (stubs) CreateCaptureExclusion(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateCaptureExclusion")
}

func (stubs) DeleteCaptureExclusion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteCaptureExclusion")
}

func (stubs) PurgeCaptureExclusion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params captureapi.PurgeCaptureExclusionParams) {
	httperr.NotImplemented(w, r, "PurgeCaptureExclusion")
}

func (stubs) ListHeldThreads(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListHeldThreadsParams) {
	httperr.NotImplemented(w, r, "ListHeldThreads")
}

func (stubs) ListHiddenMail(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListHiddenMailParams) {
	httperr.NotImplemented(w, r, "ListHiddenMail")
}

func (stubs) ListHideRules(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListHideRules")
}

func (stubs) CreateHideRule(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateHideRule")
}

func (stubs) DeleteHideRule(w nethttp.ResponseWriter, r *nethttp.Request, ruleId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DeleteHideRule")
}

func (stubs) ListCaptureOwnerIdentities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListCaptureOwnerIdentities")
}

func (stubs) CreateCaptureOwnerIdentity(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateCaptureOwnerIdentity")
}

func (stubs) DeleteCaptureOwnerIdentity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteCaptureOwnerIdentity")
}

func (stubs) RestoreCaptureOwnerIdentity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreCaptureOwnerIdentity")
}

func (stubs) ListCaptureSenders(w nethttp.ResponseWriter, r *nethttp.Request, params captureapi.ListCaptureSendersParams) {
	httperr.NotImplemented(w, r, "ListCaptureSenders")
}

func (stubs) DeleteCaptureSenderDecision(w nethttp.ResponseWriter, r *nethttp.Request, address string) {
	httperr.NotImplemented(w, r, "DeleteCaptureSenderDecision")
}

func (stubs) SetCaptureSenderDecision(w nethttp.ResponseWriter, r *nethttp.Request, address string) {
	httperr.NotImplemented(w, r, "SetCaptureSenderDecision")
}

func (stubs) GetCaptureSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetCaptureSettings")
}

func (stubs) UpdateCaptureSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateCaptureSettings")
}

func (stubs) ReadCaptureTracePipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReadCaptureTracePipeline")
}

func (stubs) ListUnroutedMail(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListUnroutedMail")
}

func (stubs) RestoreUnroutedAddress(w nethttp.ResponseWriter, r *nethttp.Request, address string) {
	httperr.NotImplemented(w, r, "RestoreUnroutedAddress")
}

func (stubs) RefuseUnroutedAddress(w nethttp.ResponseWriter, r *nethttp.Request, address string) {
	httperr.NotImplemented(w, r, "RefuseUnroutedAddress")
}

func (stubs) CatchUpOnRecord(w nethttp.ResponseWriter, r *nethttp.Request, params searchapi.CatchUpOnRecordParams) {
	httperr.NotImplemented(w, r, "CatchUpOnRecord")
}

func (stubs) ListChannelConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListChannelConnections")
}

func (stubs) ConnectChannel(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectChannel")
}

func (stubs) ListTelegramBusinessConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListTelegramBusinessConnections")
}

func (stubs) DisconnectTelegramBusinessConnection(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisconnectTelegramBusinessConnection")
}

func (stubs) ApproveTelegramBusinessConnection(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ApproveTelegramBusinessConnection")
}

func (stubs) UpdateTelegramBusinessConnectionVisibility(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateTelegramBusinessConnectionVisibility")
}

func (stubs) ListWhatsAppConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListWhatsAppConnections")
}

func (stubs) CreateWhatsAppConnection(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateWhatsAppConnection")
}

func (stubs) LookupWhatsAppPhoneNumbers(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "LookupWhatsAppPhoneNumbers")
}

func (stubs) StartWhatsAppSignup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "StartWhatsAppSignup")
}

func (stubs) WhatsAppSignupCallback(w nethttp.ResponseWriter, r *nethttp.Request, params connectorsapi.WhatsAppSignupCallbackParams) {
	httperr.NotImplemented(w, r, "WhatsAppSignupCallback")
}

func (stubs) CompleteWhatsAppSignup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CompleteWhatsAppSignup")
}

func (stubs) ListWhatsAppSignupNumbers(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListWhatsAppSignupNumbers")
}

func (stubs) DisconnectWhatsAppConnection(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisconnectWhatsAppConnection")
}

func (stubs) UpdateWhatsAppConnectionCredentials(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateWhatsAppConnectionCredentials")
}

func (stubs) CheckWhatsAppConnectionSetup(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CheckWhatsAppConnectionSetup")
}

func (stubs) GetWhatsAppConnectionVerification(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetWhatsAppConnectionVerification")
}

func (stubs) UpdateWhatsAppConnectionVisibility(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateWhatsAppConnectionVisibility")
}

func (stubs) ListZaloOAConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListZaloOAConnections")
}

func (stubs) CreateZaloOAConnection(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateZaloOAConnection")
}

func (stubs) GetZaloDomainVerification(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetZaloDomainVerification")
}

func (stubs) UpdateZaloDomainVerification(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateZaloDomainVerification")
}

func (stubs) DisconnectZaloOAConnection(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisconnectZaloOAConnection")
}

func (stubs) UpdateZaloOAConnectionCredentials(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateZaloOAConnectionCredentials")
}

func (stubs) CheckZaloOAConnectionSetup(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CheckZaloOAConnectionSetup")
}

func (stubs) UpdateZaloOAConnectionVisibility(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateZaloOAConnectionVisibility")
}

func (stubs) DisconnectChannel(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisconnectChannel")
}

func (stubs) ReplaceChannelToken(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReplaceChannelToken")
}

func (stubs) UpdateBusinessChatCapture(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateBusinessChatCapture")
}

func (stubs) GetChatConversationHandling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetChatConversationHandling")
}

func (stubs) SaveChatConversationHandling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SaveChatConversationHandling")
}

func (stubs) SetChannelConnectionLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetChannelConnectionLegalEntity")
}

func (stubs) RetryChatConnectionEvents(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetryChatConnectionEvents")
}

func (stubs) CheckTelegramBotSetup(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CheckTelegramBotSetup")
}

func (stubs) ReceiveDispactChannelEvent(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReceiveDispactChannelEvent")
}

func (stubs) ReceiveSlackChannelEvent(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReceiveSlackChannelEvent")
}

func (stubs) ReceiveTeamsBotActivity(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReceiveTeamsBotActivity")
}

func (stubs) ReceiveTeamsGraphNotification(w nethttp.ResponseWriter, r *nethttp.Request, params connectorsapi.ReceiveTeamsGraphNotificationParams) {
	httperr.NotImplemented(w, r, "ReceiveTeamsGraphNotification")
}

func (stubs) VerifyWhatsAppWebhook(w nethttp.ResponseWriter, r *nethttp.Request, params connectorsapi.VerifyWhatsAppWebhookParams) {
	httperr.NotImplemented(w, r, "VerifyWhatsAppWebhook")
}

func (stubs) ReceiveWhatsAppWebhook(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReceiveWhatsAppWebhook")
}

func (stubs) ReceiveZaloOAWebhook(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReceiveZaloOAWebhook")
}

func (stubs) UnlinkChannel(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UnlinkChannel")
}

func (stubs) GetChannelLink(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetChannelLink")
}

func (stubs) SetChannelVerbosity(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetChannelVerbosity")
}

func (stubs) LinkChannel(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "LinkChannel")
}

func (stubs) ListLinkableChannels(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, params connectorsapi.ListLinkableChannelsParams) {
	httperr.NotImplemented(w, r, "ListLinkableChannels")
}

func (stubs) PreviewChannelDelivery(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewChannelDelivery")
}

func (stubs) GetChannelDeliveryReview(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetChannelDeliveryReview")
}

func (stubs) ReviewChannelDeliveries(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReviewChannelDeliveries")
}

func (stubs) FileChannelMessage(w nethttp.ResponseWriter, r *nethttp.Request, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "FileChannelMessage")
}

func (stubs) ListChannelProviders(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListChannelProviders")
}

func (stubs) SlackChannelsOAuthCallback(w nethttp.ResponseWriter, r *nethttp.Request, params connectorsapi.SlackChannelsOAuthCallbackParams) {
	httperr.NotImplemented(w, r, "SlackChannelsOAuthCallback")
}

func (stubs) ConnectSlackChannels(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectSlackChannels")
}

func (stubs) GetSlackChannelSetup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetSlackChannelSetup")
}

func (stubs) ConnectTeamsChannels(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectTeamsChannels")
}

func (stubs) DownloadTeamsChannelPackage(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DownloadTeamsChannelPackage")
}

func (stubs) GetTeamsChannelSetup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetTeamsChannelSetup")
}

func (stubs) ReopenConversationClaim(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReopenConversationClaim")
}

func (stubs) SettleConversationClaim(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SettleConversationClaim")
}

func (stubs) TakeOverConversationClaim(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "TakeOverConversationClaim")
}

func (stubs) ColdStartReadback(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ColdStartReadback")
}

func (stubs) ColdStartPreview(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ColdStartPreview")
}

func (stubs) ListCommissionEntries(w nethttp.ResponseWriter, r *nethttp.Request, params commissionsapi.ListCommissionEntriesParams) {
	httperr.NotImplemented(w, r, "ListCommissionEntries")
}

func (stubs) GetCommissionSummary(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetCommissionSummary")
}

func (stubs) GetCommissionEntry(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCommissionEntry")
}

func (stubs) DecideCommissionEntry(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params commissionsapi.DecideCommissionEntryParams) {
	httperr.NotImplemented(w, r, "DecideCommissionEntry")
}

func (stubs) ListOpenCommitments(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListOpenCommitmentsParams) {
	httperr.NotImplemented(w, r, "ListOpenCommitments")
}

func (stubs) GetCommunicationReview(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetCommunicationReview")
}

func (stubs) RecordCommunicationContext(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RecordCommunicationContext")
}

func (stubs) CorrectCommunicationWording(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "CorrectCommunicationWording")
}

func (stubs) DirectCommunicationSend(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params communicationapi.DirectCommunicationSendParams) {
	httperr.NotImplemented(w, r, "DirectCommunicationSend")
}

func (stubs) ListCompanies(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.ListCompaniesParams) {
	httperr.NotImplemented(w, r, "ListCompanies")
}

func (stubs) CreateCompany(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.CreateCompanyParams) {
	httperr.NotImplemented(w, r, "CreateCompany")
}

func (stubs) GetCompanyForAddress(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.GetCompanyForAddressParams) {
	httperr.NotImplemented(w, r, "GetCompanyForAddress")
}

func (stubs) ArchiveCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.ArchiveCompanyParams) {
	httperr.NotImplemented(w, r, "ArchiveCompany")
}

func (stubs) GetCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompany")
}

func (stubs) UpdateCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.UpdateCompanyParams) {
	httperr.NotImplemented(w, r, "UpdateCompany")
}

func (stubs) GetCompany360(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompany360Params) {
	httperr.NotImplemented(w, r, "GetCompany360")
}

func (stubs) GetCompanyAccess(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompanyAccessParams) {
	httperr.NotImplemented(w, r, "GetCompanyAccess")
}

func (stubs) AskAboutCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AskAboutCompany")
}

func (stubs) GetCompanyBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompanyBriefParams) {
	httperr.NotImplemented(w, r, "GetCompanyBrief")
}

func (stubs) RegenerateCompanyBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.RegenerateCompanyBriefParams) {
	httperr.NotImplemented(w, r, "RegenerateCompanyBrief")
}

func (stubs) GetCompanyCaptureTriage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyCaptureTriage")
}

func (stubs) ListCompanyContacts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.ListCompanyContactsParams) {
	httperr.NotImplemented(w, r, "ListCompanyContacts")
}

func (stubs) ListCompanyContracts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contractsapi.ListCompanyContractsParams) {
	httperr.NotImplemented(w, r, "ListCompanyContracts")
}

func (stubs) GetCompanyCoverage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompanyCoverageParams) {
	httperr.NotImplemented(w, r, "GetCompanyCoverage")
}

func (stubs) DeepReadCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeepReadCompany")
}

func (stubs) ListCompanyDocuments(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params attachmentsapi.ListCompanyDocumentsParams) {
	httperr.NotImplemented(w, r, "ListCompanyDocuments")
}

func (stubs) GetCompanyDossier(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyDossier")
}

func (stubs) RefreshCompanyDossier(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RefreshCompanyDossier")
}

func (stubs) DraftCompanyEmail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftCompanyEmail")
}

func (stubs) ScrapeCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ScrapeCompany")
}

func (stubs) GetClaimEvidence(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, entityType string, entityId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetClaimEvidence")
}

func (stubs) ListCompanyFacts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCompanyFacts")
}

func (stubs) CreateCompanyFact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.CreateCompanyFactParams) {
	httperr.NotImplemented(w, r, "CreateCompanyFact")
}

func (stubs) DeleteCompanyFact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, factKey commonapi.FactKey, params companiesapi.DeleteCompanyFactParams) {
	httperr.NotImplemented(w, r, "DeleteCompanyFact")
}

func (stubs) UpdateCompanyFact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, factKey commonapi.FactKey, params companiesapi.UpdateCompanyFactParams) {
	httperr.NotImplemented(w, r, "UpdateCompanyFact")
}

func (stubs) ConfirmCompanyFact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, factKey commonapi.FactKey, params companiesapi.ConfirmCompanyFactParams) {
	httperr.NotImplemented(w, r, "ConfirmCompanyFact")
}

func (stubs) ListCompanyFinanceMatches(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCompanyFinanceMatches")
}

func (stubs) GetCompanyFinanceSummary(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyFinanceSummary")
}

func (stubs) GetCompanyGraph(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyGraph")
}

func (stubs) GetCompanyGrowthFit(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyGrowthFit")
}

func (stubs) RefreshCompanyGrowthFit(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RefreshCompanyGrowthFit")
}

func (stubs) GetCompanyHierarchyRollup(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompanyHierarchyRollupParams) {
	httperr.NotImplemented(w, r, "GetCompanyHierarchyRollup")
}

func (stubs) ListIntroPaths(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListIntroPaths")
}

func (stubs) DraftIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftIntroRequest")
}

func (stubs) ListCompanyLinkCandidates(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCompanyLinkCandidates")
}

func (stubs) LinkCompanyContacts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.LinkCompanyContactsParams) {
	httperr.NotImplemented(w, r, "LinkCompanyContacts")
}

func (stubs) GetCompanyLinkedInReach(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyLinkedInReach")
}

func (stubs) GetCompanyLogo(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyLogo")
}

func (stubs) GetCompanyLogoIcon(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyLogoIcon")
}

func (stubs) MergeCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.MergeCompanyParams) {
	httperr.NotImplemented(w, r, "MergeCompany")
}

func (stubs) ListCompanyOfferedValues(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCompanyOfferedValues")
}

func (stubs) EndPartnerProgram(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.EndPartnerProgramParams) {
	httperr.NotImplemented(w, r, "EndPartnerProgram")
}

func (stubs) GetPartner(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetPartnerParams) {
	httperr.NotImplemented(w, r, "GetPartner")
}

func (stubs) UpsertPartner(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.UpsertPartnerParams) {
	httperr.NotImplemented(w, r, "UpsertPartner")
}

func (stubs) SetUpPartner(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.SetUpPartnerParams) {
	httperr.NotImplemented(w, r, "SetUpPartner")
}

func (stubs) ListCompanyProfileFields(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCompanyProfileFields")
}

func (stubs) UpdateCompanyProfileField(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, field commonapi.ProfileFieldKey, params companiesapi.UpdateCompanyProfileFieldParams) {
	httperr.NotImplemented(w, r, "UpdateCompanyProfileField")
}

func (stubs) ConfirmCompanyProfileField(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, field commonapi.ProfileFieldKey, params companiesapi.ConfirmCompanyProfileFieldParams) {
	httperr.NotImplemented(w, r, "ConfirmCompanyProfileField")
}

func (stubs) RejectCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.RejectCompanyParams) {
	httperr.NotImplemented(w, r, "RejectCompany")
}

func (stubs) GetCompanyScan(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyScan")
}

func (stubs) EnsureCompanyScan(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "EnsureCompanyScan")
}

func (stubs) ShareCompanyContacts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.ShareCompanyContactsParams) {
	httperr.NotImplemented(w, r, "ShareCompanyContacts")
}

func (stubs) GetLatestSiteRead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetLatestSiteReadParams) {
	httperr.NotImplemented(w, r, "GetLatestSiteRead")
}

func (stubs) GetSiteRead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, readId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetSiteRead")
}

func (stubs) GetCompanyStrength(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetCompanyStrength")
}

func (stubs) RestoreCompanySuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.RestoreCompanySuggestionParams) {
	httperr.NotImplemented(w, r, "RestoreCompanySuggestion")
}

func (stubs) DismissCompanySuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DismissCompanySuggestion")
}

func (stubs) TechnicalEnrichCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "TechnicalEnrichCompany")
}

func (stubs) GetLatestTechnicalEnrich(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetLatestTechnicalEnrichParams) {
	httperr.NotImplemented(w, r, "GetLatestTechnicalEnrich")
}

func (stubs) GetCompanyVatCheck(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.GetCompanyVatCheckParams) {
	httperr.NotImplemented(w, r, "GetCompanyVatCheck")
}

func (stubs) RequestCompanyVatCheck(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RequestCompanyVatCheck")
}

func (stubs) AcknowledgeCompanyView(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcknowledgeCompanyView")
}

func (stubs) GetAnchorCompany(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.GetAnchorCompanyParams) {
	httperr.NotImplemented(w, r, "GetAnchorCompany")
}

func (stubs) PutAnchorCompany(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PutAnchorCompany")
}

func (stubs) ListCompanyTypes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListCompanyTypes")
}

func (stubs) GetAnchorCompanyContext(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.GetAnchorCompanyContextParams) {
	httperr.NotImplemented(w, r, "GetAnchorCompanyContext")
}

func (stubs) GetAnchorCompanyContextCapabilities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAnchorCompanyContextCapabilities")
}

func (stubs) DeleteAnchorCompanyLogo(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeleteAnchorCompanyLogo")
}

func (stubs) UploadAnchorCompanyLogo(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UploadAnchorCompanyLogo")
}

func (stubs) DeleteAnchorCompanyLogoIcon(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeleteAnchorCompanyLogoIcon")
}

func (stubs) UploadAnchorCompanyLogoIcon(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UploadAnchorCompanyLogoIcon")
}

func (stubs) StartAnchorCompanySiteRead(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.StartAnchorCompanySiteReadParams) {
	httperr.NotImplemented(w, r, "StartAnchorCompanySiteRead")
}

func (stubs) GetAnchorCompanySiteRead(w nethttp.ResponseWriter, r *nethttp.Request, readId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetAnchorCompanySiteRead")
}

func (stubs) ConfirmAnchorCompanySiteRead(w nethttp.ResponseWriter, r *nethttp.Request, readId openapi_types.UUID, params companiesapi.ConfirmAnchorCompanySiteReadParams) {
	httperr.NotImplemented(w, r, "ConfirmAnchorCompanySiteRead")
}

func (stubs) GetAnchorCompanySiteReadLogo(w nethttp.ResponseWriter, r *nethttp.Request, readId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetAnchorCompanySiteReadLogo")
}

func (stubs) MessageAnchorCompanySiteRead(w nethttp.ResponseWriter, r *nethttp.Request, readId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "MessageAnchorCompanySiteRead")
}

func (stubs) ListConfirmSubmissions(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListConfirmSubmissionsParams) {
	httperr.NotImplemented(w, r, "ListConfirmSubmissions")
}

func (stubs) ResolveConfirmSubmission(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ResolveConfirmSubmission")
}

func (stubs) ListConnectors(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListConnectors")
}

func (stubs) CancelConnectorBackfill(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.CancelConnectorBackfillParams) {
	httperr.NotImplemented(w, r, "CancelConnectorBackfill")
}

func (stubs) GetConnectorBackfillStatus(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.GetConnectorBackfillStatusParams) {
	httperr.NotImplemented(w, r, "GetConnectorBackfillStatus")
}

func (stubs) StartConnectorBackfill(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.StartConnectorBackfillParams) {
	httperr.NotImplemented(w, r, "StartConnectorBackfill")
}

func (stubs) UploadConnectorHistoryFile(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.UploadConnectorHistoryFileParams) {
	httperr.NotImplemented(w, r, "UploadConnectorHistoryFile")
}

func (stubs) StartConnectorHistoryFile(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.StartConnectorHistoryFileParams) {
	httperr.NotImplemented(w, r, "StartConnectorHistoryFile")
}

func (stubs) ListConnectorBackfillFolders(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.ListConnectorBackfillFoldersParams) {
	httperr.NotImplemented(w, r, "ListConnectorBackfillFolders")
}

func (stubs) PreviewConnectorBackfill(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params captureapi.PreviewConnectorBackfillParams) {
	httperr.NotImplemented(w, r, "PreviewConnectorBackfill")
}

func (stubs) ConnectorOAuthCallback(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.ConnectorOAuthCallbackParams) {
	httperr.NotImplemented(w, r, "ConnectorOAuthCallback")
}

func (stubs) ConnectConnector(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider) {
	httperr.NotImplemented(w, r, "ConnectConnector")
}

func (stubs) ListConnectorContainers(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.ListConnectorContainersParams) {
	httperr.NotImplemented(w, r, "ListConnectorContainers")
}

func (stubs) SetConnectorContextTag(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.SetConnectorContextTagParams) {
	httperr.NotImplemented(w, r, "SetConnectorContextTag")
}

func (stubs) DisconnectConnector(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.DisconnectConnectorParams) {
	httperr.NotImplemented(w, r, "DisconnectConnector")
}

func (stubs) SetConnectorHistoryBaseline(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.SetConnectorHistoryBaselineParams) {
	httperr.NotImplemented(w, r, "SetConnectorHistoryBaseline")
}

func (stubs) SetConnectorMailPosture(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.SetConnectorMailPostureParams) {
	httperr.NotImplemented(w, r, "SetConnectorMailPosture")
}

func (stubs) SetConnectorSignatureEnrichment(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.SetConnectorSignatureEnrichmentParams) {
	httperr.NotImplemented(w, r, "SetConnectorSignatureEnrichment")
}

func (stubs) DismissConnectorSilence(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.CaptureProvider, params connectorsapi.DismissConnectorSilenceParams) {
	httperr.NotImplemented(w, r, "DismissConnectorSilence")
}

func (stubs) ListConsentPurposes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListConsentPurposes")
}

func (stubs) CreateConsentPurpose(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateConsentPurpose")
}

func (stubs) ListConsentPurposeSendCounts(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListConsentPurposeSendCountsParams) {
	httperr.NotImplemented(w, r, "ListConsentPurposeSendCounts")
}

func (stubs) ArchiveConsentPurpose(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveConsentPurpose")
}

func (stubs) RenameConsentPurpose(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RenameConsentPurpose")
}

func (stubs) ListContacts(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.ListContactsParams) {
	httperr.NotImplemented(w, r, "ListContacts")
}

func (stubs) CreateContact(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.CreateContactParams) {
	httperr.NotImplemented(w, r, "CreateContact")
}

func (stubs) ImportCardPhoto(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ImportCardPhoto")
}

func (stubs) DismissRelationshipNudges(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DismissRelationshipNudges")
}

func (stubs) QuickCaptureContact(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.QuickCaptureContactParams) {
	httperr.NotImplemented(w, r, "QuickCaptureContact")
}

func (stubs) ImportVCards(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.ImportVCardsParams) {
	httperr.NotImplemented(w, r, "ImportVCards")
}

func (stubs) ArchiveContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.ArchiveContactParams) {
	httperr.NotImplemented(w, r, "ArchiveContact")
}

func (stubs) GetContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContact")
}

func (stubs) UpdateContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.UpdateContactParams) {
	httperr.NotImplemented(w, r, "UpdateContact")
}

func (stubs) GetContact360(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.GetContact360Params) {
	httperr.NotImplemented(w, r, "GetContact360")
}

func (stubs) GetContactAccess(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.GetContactAccessParams) {
	httperr.NotImplemented(w, r, "GetContactAccess")
}

func (stubs) RetractAcquisitionRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetractAcquisitionRequest")
}

func (stubs) GetContactBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactBrief")
}

func (stubs) RegenerateContactBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RegenerateContactBrief")
}

func (stubs) RecordConversationClaim(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RecordConversationClaim")
}

func (stubs) GetContactConsent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactConsent")
}

func (stubs) RecordConsent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.RecordConsentParams) {
	httperr.NotImplemented(w, r, "RecordConsent")
}

func (stubs) ListContactOverrides(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.ListContactOverridesParams) {
	httperr.NotImplemented(w, r, "ListContactOverrides")
}

func (stubs) RevokeOverride(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, overrideId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevokeOverride")
}

func (stubs) RequestDetailsConfirmation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.RequestDetailsConfirmationParams) {
	httperr.NotImplemented(w, r, "RequestDetailsConfirmation")
}

func (stubs) IssueDoubleOptIn(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.IssueDoubleOptInParams) {
	httperr.NotImplemented(w, r, "IssueDoubleOptIn")
}

func (stubs) GetContactConsentGuard(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactConsentGuard")
}

func (stubs) UnmarkContactKnownPersonally(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UnmarkContactKnownPersonally")
}

func (stubs) MarkContactKnownPersonally(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "MarkContactKnownPersonally")
}

func (stubs) PreviewControllerMail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.PreviewControllerMailParams) {
	httperr.NotImplemented(w, r, "PreviewControllerMail")
}

func (stubs) ExportContactOptOutRecords(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ExportContactOptOutRecords")
}

func (stubs) SendPrivacyNotice(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params complianceapi.SendPrivacyNoticeParams) {
	httperr.NotImplemented(w, r, "SendPrivacyNotice")
}

func (stubs) RecordQualifyingEvent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RecordQualifyingEvent")
}

func (stubs) RetractQualifyingEvent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, eventId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RetractQualifyingEvent")
}

func (stubs) ListContactStops(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListContactStops")
}

func (stubs) SuppressContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SuppressContact")
}

func (stubs) LiftSuppression(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, suppressionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "LiftSuppression")
}

func (stubs) LiftContactRestriction(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, suppressionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "LiftContactRestriction")
}

func (stubs) ListContactConversationSuggestions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListContactConversationSuggestions")
}

func (stubs) DraftContactEmail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftContactEmail")
}

func (stubs) LinkContactEmployer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.LinkContactEmployerParams) {
	httperr.NotImplemented(w, r, "LinkContactEmployer")
}

func (stubs) PreviewContactEmploymentImport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewContactEmploymentImport")
}

func (stubs) ApplyContactEmploymentImport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ApplyContactEmploymentImport")
}

func (stubs) CreateContactEnrichmentRun(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params integrationsapi.CreateContactEnrichmentRunParams) {
	httperr.NotImplemented(w, r, "CreateContactEnrichmentRun")
}

func (stubs) GetContactEnrichmentRun(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, runId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetContactEnrichmentRun")
}

func (stubs) GetContactGraph(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactGraph")
}

func (stubs) ClearContactImpersonationWarning(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ClearContactImpersonationWarning")
}

func (stubs) DraftIntroNote(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftIntroNote")
}

func (stubs) ListIntroRequests(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListIntroRequests")
}

func (stubs) CreateIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CreateIntroRequest")
}

func (stubs) RecordIntroduction(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RecordIntroduction")
}

func (stubs) MergeContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.MergeContactParams) {
	httperr.NotImplemented(w, r, "MergeContact")
}

func (stubs) RestoreContactMoment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contactsapi.RestoreContactMomentParams) {
	httperr.NotImplemented(w, r, "RestoreContactMoment")
}

func (stubs) DismissContactMoment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DismissContactMoment")
}

func (stubs) GetContactNetwork(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetContactNetwork")
}

func (stubs) RestoreRelationshipNudge(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreRelationshipNudge")
}

func (stubs) GetRelationshipNudge(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetRelationshipNudge")
}

func (stubs) DismissRelationshipNudge(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DismissRelationshipNudge")
}

func (stubs) GetContactProfileFields(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactProfileFields")
}

func (stubs) RestoreContactProfileField(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, field commonapi.ContactProfileFieldKey, params contactsapi.RestoreContactProfileFieldParams) {
	httperr.NotImplemented(w, r, "RestoreContactProfileField")
}

func (stubs) PublishCapturedContact(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PublishCapturedContact")
}

func (stubs) RunContactResearch(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RunContactResearch")
}

func (stubs) SaveContactResearch(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SaveContactResearch")
}

func (stubs) GetContactStrength(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContactStrength")
}

func (stubs) AcknowledgeContactView(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcknowledgeContactView")
}

func (stubs) SearchContext(w nethttp.ResponseWriter, r *nethttp.Request, params searchapi.SearchContextParams) {
	httperr.NotImplemented(w, r, "SearchContext")
}

func (stubs) CreateContract(w nethttp.ResponseWriter, r *nethttp.Request, params contractsapi.CreateContractParams) {
	httperr.NotImplemented(w, r, "CreateContract")
}

func (stubs) ArchiveContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveContract")
}

func (stubs) GetContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetContract")
}

func (stubs) UpdateContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contractsapi.UpdateContractParams) {
	httperr.NotImplemented(w, r, "UpdateContract")
}

func (stubs) CancelContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contractsapi.CancelContractParams) {
	httperr.NotImplemented(w, r, "CancelContract")
}

func (stubs) RenewContract(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contractsapi.RenewContractParams) {
	httperr.NotImplemented(w, r, "RenewContract")
}

func (stubs) ChangeContractStatus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params contractsapi.ChangeContractStatusParams) {
	httperr.NotImplemented(w, r, "ChangeContractStatus")
}

func (stubs) ListCustomFields(w nethttp.ResponseWriter, r *nethttp.Request, params customfieldsapi.ListCustomFieldsParams) {
	httperr.NotImplemented(w, r, "ListCustomFields")
}

func (stubs) CreateCustomField(w nethttp.ResponseWriter, r *nethttp.Request, params customfieldsapi.CreateCustomFieldParams) {
	httperr.NotImplemented(w, r, "CreateCustomField")
}

func (stubs) RenameCustomField(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params customfieldsapi.RenameCustomFieldParams) {
	httperr.NotImplemented(w, r, "RenameCustomField")
}

func (stubs) ListCustomFieldChoiceUse(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCustomFieldChoiceUse")
}

func (stubs) ListCustomFieldLiveLists(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCustomFieldLiveLists")
}

func (stubs) UpdateCustomFieldOptions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params customfieldsapi.UpdateCustomFieldOptionsParams) {
	httperr.NotImplemented(w, r, "UpdateCustomFieldOptions")
}

func (stubs) RetireCustomField(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params customfieldsapi.RetireCustomFieldParams) {
	httperr.NotImplemented(w, r, "RetireCustomField")
}

func (stubs) ListDataSubjectRequests(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListDataSubjectRequestsParams) {
	httperr.NotImplemented(w, r, "ListDataSubjectRequests")
}

func (stubs) CreateDataSubjectRequest(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.CreateDataSubjectRequestParams) {
	httperr.NotImplemented(w, r, "CreateDataSubjectRequest")
}

func (stubs) GetDataSubjectRequestDeadline(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.GetDataSubjectRequestDeadlineParams) {
	httperr.NotImplemented(w, r, "GetDataSubjectRequestDeadline")
}

func (stubs) UpdateDataSubjectRequest(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateDataSubjectRequest")
}

func (stubs) DownloadDataSubjectPackage(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DownloadDataSubjectPackage")
}

func (stubs) GetPendingMarginceChanges(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetPendingMarginceChanges")
}

func (stubs) UndoMarginceChanges(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UndoMarginceChanges")
}

func (stubs) ListDealRooms(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListDealRoomsParams) {
	httperr.NotImplemented(w, r, "ListDealRooms")
}

func (stubs) CreateDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.CreateDealRoomParams) {
	httperr.NotImplemented(w, r, "CreateDealRoom")
}

func (stubs) ArchiveDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ArchiveDealRoomParams) {
	httperr.NotImplemented(w, r, "ArchiveDealRoom")
}

func (stubs) GetDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealRoom")
}

func (stubs) UpdateDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.UpdateDealRoomParams) {
	httperr.NotImplemented(w, r, "UpdateDealRoom")
}

func (stubs) GetDealRoomBrief(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealRoomBrief")
}

func (stubs) CloseDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CloseDealRoom")
}

func (stubs) ListDealRoomDocuments(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListDealRoomDocuments")
}

func (stubs) AddDealRoomDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AddDealRoomDocument")
}

func (stubs) RemoveDealRoomDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, documentId openapi_types.UUID, params dealsapi.RemoveDealRoomDocumentParams) {
	httperr.NotImplemented(w, r, "RemoveDealRoomDocument")
}

func (stubs) UpdateDealRoomDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, documentId openapi_types.UUID, params dealsapi.UpdateDealRoomDocumentParams) {
	httperr.NotImplemented(w, r, "UpdateDealRoomDocument")
}

func (stubs) SetDealRoomExpiry(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.SetDealRoomExpiryParams) {
	httperr.NotImplemented(w, r, "SetDealRoomExpiry")
}

func (stubs) ListDealRoomParticipants(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ListDealRoomParticipantsParams) {
	httperr.NotImplemented(w, r, "ListDealRoomParticipants")
}

func (stubs) InviteDealRoomParticipant(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "InviteDealRoomParticipant")
}

func (stubs) UpdateDealRoomParticipant(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, participantId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateDealRoomParticipant")
}

func (stubs) ResendDealRoomInvitation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, participantId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ResendDealRoomInvitation")
}

func (stubs) RevokeDealRoomParticipant(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, participantId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevokeDealRoomParticipant")
}

func (stubs) PauseDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PauseDealRoom")
}

func (stubs) PreviewDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewDealRoom")
}

func (stubs) ResumeDealRoom(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ResumeDealRoom")
}

func (stubs) ListDealRoomThreads(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ListDealRoomThreadsParams) {
	httperr.NotImplemented(w, r, "ListDealRoomThreads")
}

func (stubs) OpenDealRoomThread(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "OpenDealRoomThread")
}

func (stubs) ReplyDealRoomThread(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, threadId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ReplyDealRoomThread")
}

func (stubs) ResolveDealRoomThread(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, threadId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ResolveDealRoomThread")
}

func (stubs) ListDealSuggestions(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListDealSuggestionsParams) {
	httperr.NotImplemented(w, r, "ListDealSuggestions")
}

func (stubs) GetDealSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealSuggestion")
}

func (stubs) AcceptDealSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.AcceptDealSuggestionParams) {
	httperr.NotImplemented(w, r, "AcceptDealSuggestion")
}

func (stubs) DismissDealSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.DismissDealSuggestionParams) {
	httperr.NotImplemented(w, r, "DismissDealSuggestion")
}

func (stubs) ListDeals(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListDealsParams) {
	httperr.NotImplemented(w, r, "ListDeals")
}

func (stubs) CreateDeal(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.CreateDealParams) {
	httperr.NotImplemented(w, r, "CreateDeal")
}

func (stubs) ListAtRiskRelationships(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListAtRiskRelationshipsParams) {
	httperr.NotImplemented(w, r, "ListAtRiskRelationships")
}

func (stubs) DraftDealFollowUps(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.DraftDealFollowUpsParams) {
	httperr.NotImplemented(w, r, "DraftDealFollowUps")
}

func (stubs) ListSlippingDeals(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListSlippingDealsParams) {
	httperr.NotImplemented(w, r, "ListSlippingDeals")
}

func (stubs) ArchiveDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ArchiveDealParams) {
	httperr.NotImplemented(w, r, "ArchiveDeal")
}

func (stubs) GetDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDeal")
}

func (stubs) UpdateDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.UpdateDealParams) {
	httperr.NotImplemented(w, r, "UpdateDeal")
}

func (stubs) AdvanceDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.AdvanceDealParams) {
	httperr.NotImplemented(w, r, "AdvanceDeal")
}

func (stubs) AcceptAppliedDealChange(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, changeId openapi_types.UUID, params dealsapi.AcceptAppliedDealChangeParams) {
	httperr.NotImplemented(w, r, "AcceptAppliedDealChange")
}

func (stubs) CorrectDealCloseDay(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.CorrectDealCloseDayParams) {
	httperr.NotImplemented(w, r, "CorrectDealCloseDay")
}

func (stubs) GetDealCommitments(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetDealCommitments")
}

func (stubs) GetDealCoverage(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetDealCoverage")
}

func (stubs) ListDealDocuments(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params attachmentsapi.ListDealDocumentsParams) {
	httperr.NotImplemented(w, r, "ListDealDocuments")
}

func (stubs) UnhideDealDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, attachmentId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UnhideDealDocument")
}

func (stubs) HideDealDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, attachmentId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "HideDealDocument")
}

func (stubs) ListDealLegalReviews(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListDealLegalReviews")
}

func (stubs) RequestLegalReview(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RequestLegalReview")
}

func (stubs) GetDealLines(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealLines")
}

func (stubs) AddDealLine(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AddDealLine")
}

func (stubs) UseDealEstimate(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UseDealEstimate")
}

func (stubs) RemoveDealLine(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, lineId openapi_types.UUID, params dealsapi.RemoveDealLineParams) {
	httperr.NotImplemented(w, r, "RemoveDealLine")
}

func (stubs) UpdateDealLine(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, lineId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateDealLine")
}

func (stubs) ClearDealManagerRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ClearDealManagerRequest")
}

func (stubs) RequestDealManager(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RequestDealManager")
}

func (stubs) ListDealMarginceChanges(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ListDealMarginceChangesParams) {
	httperr.NotImplemented(w, r, "ListDealMarginceChanges")
}

func (stubs) MergeDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.MergeDealParams) {
	httperr.NotImplemented(w, r, "MergeDeal")
}

func (stubs) MoveDealPipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.MoveDealPipelineParams) {
	httperr.NotImplemented(w, r, "MoveDealPipeline")
}

func (stubs) UndoDealPipelineMove(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.UndoDealPipelineMoveParams) {
	httperr.NotImplemented(w, r, "UndoDealPipelineMove")
}

func (stubs) RestoreDealMove(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.RestoreDealMoveParams) {
	httperr.NotImplemented(w, r, "RestoreDealMove")
}

func (stubs) DismissDealMove(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DismissDealMove")
}

func (stubs) ListDealOffers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.ListDealOffersParams) {
	httperr.NotImplemented(w, r, "ListDealOffers")
}

func (stubs) CreateOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.CreateOfferParams) {
	httperr.NotImplemented(w, r, "CreateOffer")
}

func (stubs) ListDealOutcomeReviews(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListDealOutcomeReviews")
}

func (stubs) CreateDealOutcomeReview(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CreateDealOutcomeReview")
}

func (stubs) ListDealProducts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListDealProducts")
}

func (stubs) ReplaceDealProducts(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReplaceDealProducts")
}

func (stubs) ProgressDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.ProgressDealParams) {
	httperr.NotImplemented(w, r, "ProgressDeal")
}

func (stubs) ProposeDealRoles(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ProposeDealRoles")
}

func (stubs) ListStageEvidence(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListStageEvidence")
}

func (stubs) RevertStageProgression(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, approvalId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevertStageProgression")
}

func (stubs) ListDealStakeholders(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListDealStakeholders")
}

func (stubs) GetDealStatus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.GetDealStatusParams) {
	httperr.NotImplemented(w, r, "GetDealStatus")
}

func (stubs) GetDealViability(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealViability")
}

func (stubs) PreviewWinBilling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.PreviewWinBillingParams) {
	httperr.NotImplemented(w, r, "PreviewWinBilling")
}

func (stubs) GetDealWinEvidence(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetDealWinEvidence")
}

func (stubs) ListDedupeCandidates(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.ListDedupeCandidatesParams) {
	httperr.NotImplemented(w, r, "ListDedupeCandidates")
}

func (stubs) GetDedupeCandidate(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetDedupeCandidate")
}

func (stubs) DisposeDedupeCandidate(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DisposeDedupeCandidate")
}

func (stubs) UndoDedupeDisposition(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UndoDedupeDisposition")
}

func (stubs) ListContactCases(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.ListContactCasesParams) {
	httperr.NotImplemented(w, r, "ListContactCases")
}

func (stubs) GetContactCase(w nethttp.ResponseWriter, r *nethttp.Request, contactId openapi_types.UUID, params contactsapi.GetContactCaseParams) {
	httperr.NotImplemented(w, r, "GetContactCase")
}

func (stubs) MergeContactCase(w nethttp.ResponseWriter, r *nethttp.Request, contactId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "MergeContactCase")
}

func (stubs) PreviewContactCaseMerge(w nethttp.ResponseWriter, r *nethttp.Request, contactId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "PreviewContactCaseMerge")
}

func (stubs) GetContactCaseSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetContactCaseSettings")
}

func (stubs) UpdateContactCaseSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateContactCaseSettings")
}

func (stubs) GetMorningDigest(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMorningDigest")
}

func (stubs) GetEmailSignatureTemplate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetEmailSignatureTemplate")
}

func (stubs) SaveEmailSignatureTemplate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveEmailSignatureTemplate")
}

func (stubs) SendCompanyEmail(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.SendCompanyEmailParams) {
	httperr.NotImplemented(w, r, "SendCompanyEmail")
}

func (stubs) PreviewAccountSendAuthorization(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewAccountSendAuthorization")
}

func (stubs) PreviewEmailSignOff(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewEmailSignOff")
}

func (stubs) EmbedReindexStart(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "EmbedReindexStart")
}

func (stubs) EmbedReindexIdentities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "EmbedReindexIdentities")
}

func (stubs) EmbedReindexPreview(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "EmbedReindexPreview")
}

func (stubs) EmbedReindexStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "EmbedReindexStatus")
}

func (stubs) BackfillEmploymentImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "BackfillEmploymentImport")
}

func (stubs) ResolveEntities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ResolveEntities")
}

func (stubs) ListExistingCustomerNotices(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListExistingCustomerNotices")
}

func (stubs) DeclareExistingCustomerNotice(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeclareExistingCustomerNotice")
}

func (stubs) WithdrawExistingCustomerNotice(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawExistingCustomerNotice")
}

func (stubs) CreateFilteredExport(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateFilteredExport")
}

func (stubs) DownloadExportBundle(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DownloadExportBundle")
}

func (stubs) ExtOauthCallback(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.ExtOAuthProvider, params extensionsapi.ExtOauthCallbackParams) {
	httperr.NotImplemented(w, r, "ExtOauthCallback")
}

func (stubs) ConnectExtOauth(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.ExtOAuthProvider) {
	httperr.NotImplemented(w, r, "ConnectExtOauth")
}

func (stubs) ListExtensionHistory(w nethttp.ResponseWriter, r *nethttp.Request, params extensionsapi.ListExtensionHistoryParams) {
	httperr.NotImplemented(w, r, "ListExtensionHistory")
}

func (stubs) ListExtensionReports(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListExtensionReports")
}

func (stubs) ListExtensions(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListExtensions")
}

func (stubs) GetExtensionSettings(w nethttp.ResponseWriter, r *nethttp.Request, name string) {
	httperr.NotImplemented(w, r, "GetExtensionSettings")
}

func (stubs) UpdateExtensionSettings(w nethttp.ResponseWriter, r *nethttp.Request, name string) {
	httperr.NotImplemented(w, r, "UpdateExtensionSettings")
}

func (stubs) GetFieldHistory(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.GetFieldHistoryParams) {
	httperr.NotImplemented(w, r, "GetFieldHistory")
}

func (stubs) PreviewFilter(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewFilter")
}

func (stubs) ProposeFilter(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ProposeFilter")
}

func (stubs) GetFilterVocabulary(w nethttp.ResponseWriter, r *nethttp.Request, params viewsapi.GetFilterVocabularyParams) {
	httperr.NotImplemented(w, r, "GetFilterVocabulary")
}

func (stubs) GetCustomerPayments(w nethttp.ResponseWriter, r *nethttp.Request, params financeapi.GetCustomerPaymentsParams) {
	httperr.NotImplemented(w, r, "GetCustomerPayments")
}

func (stubs) DownloadFinanceInvoicePdf(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DownloadFinanceInvoicePdf")
}

func (stubs) DisconnectFinanceSource(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DisconnectFinanceSource")
}

func (stubs) GetFinanceSource(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetFinanceSource")
}

func (stubs) ConnectFinanceSource(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectFinanceSource")
}

func (stubs) ListFinanceSourceCustomers(w nethttp.ResponseWriter, r *nethttp.Request, params financeapi.ListFinanceSourceCustomersParams) {
	httperr.NotImplemented(w, r, "ListFinanceSourceCustomers")
}

func (stubs) UnlinkFinanceSourceCustomer(w nethttp.ResponseWriter, r *nethttp.Request, externalId string) {
	httperr.NotImplemented(w, r, "UnlinkFinanceSourceCustomer")
}

func (stubs) LinkFinanceSourceCustomer(w nethttp.ResponseWriter, r *nethttp.Request, externalId string) {
	httperr.NotImplemented(w, r, "LinkFinanceSourceCustomer")
}

func (stubs) ListFinanceCustomerMatches(w nethttp.ResponseWriter, r *nethttp.Request, params financeapi.ListFinanceCustomerMatchesParams) {
	httperr.NotImplemented(w, r, "ListFinanceCustomerMatches")
}

func (stubs) ConfirmFinanceCustomerMatches(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConfirmFinanceCustomerMatches")
}

func (stubs) SyncFinanceSource(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SyncFinanceSource")
}

func (stubs) GetForecast(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetForecastParams) {
	httperr.NotImplemented(w, r, "GetForecast")
}

func (stubs) GetForecastAssurance(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetForecastAssuranceParams) {
	httperr.NotImplemented(w, r, "GetForecastAssurance")
}

func (stubs) GetForecastAssuranceEnforcement(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetForecastAssuranceEnforcement")
}

func (stubs) SetForecastAssuranceEnforcement(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetForecastAssuranceEnforcement")
}

func (stubs) ListInputChecks(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListInputChecksParams) {
	httperr.NotImplemented(w, r, "ListInputChecks")
}

func (stubs) CloseLostInputCheck(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "CloseLostInputCheck")
}

func (stubs) ResolveInputCheck(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ResolveInputCheck")
}

func (stubs) WaitInputCheck(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "WaitInputCheck")
}

func (stubs) PreviewForecastAssurance(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewForecastAssurance")
}

func (stubs) StartForecastAssuranceRun(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "StartForecastAssuranceRun")
}

func (stubs) ListForecastCalls(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.ListForecastCallsParams) {
	httperr.NotImplemented(w, r, "ListForecastCalls")
}

func (stubs) RecordForecastCall(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.RecordForecastCallParams) {
	httperr.NotImplemented(w, r, "RecordForecastCall")
}

func (stubs) GetForecastFocus(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetForecastFocusParams) {
	httperr.NotImplemented(w, r, "GetForecastFocus")
}

func (stubs) GetForecastMovement(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetForecastMovementParams) {
	httperr.NotImplemented(w, r, "GetForecastMovement")
}

func (stubs) GetRevenueByMonth(w nethttp.ResponseWriter, r *nethttp.Request, params reportsapi.GetRevenueByMonthParams) {
	httperr.NotImplemented(w, r, "GetRevenueByMonth")
}

func (stubs) OpenForecastShare(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "OpenForecastShare")
}

func (stubs) ExportForecastShare(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "ExportForecastShare")
}

func (stubs) ListForecastShares(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListForecastShares")
}

func (stubs) CreateForecastShare(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateForecastShare")
}

func (stubs) RevokeForecastShare(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevokeForecastShare")
}

func (stubs) GetForecastStageChances(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetForecastStageChances")
}

func (stubs) ListFxRates(w nethttp.ResponseWriter, r *nethttp.Request, params ratesapi.ListFxRatesParams) {
	httperr.NotImplemented(w, r, "ListFxRates")
}

func (stubs) SetFxRate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetFxRate")
}

func (stubs) ListFxRateCurrencies(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListFxRateCurrencies")
}

func (stubs) ProposeFxRateRefresh(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ProposeFxRateRefresh")
}

func (stubs) RemoveFxRate(w nethttp.ResponseWriter, r *nethttp.Request, from string) {
	httperr.NotImplemented(w, r, "RemoveFxRate")
}

func (stubs) RecordCallOutcome(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.RecordCallOutcomeParams) {
	httperr.NotImplemented(w, r, "RecordCallOutcome")
}

func (stubs) UndoCallOutcome(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.UndoCallOutcomeParams) {
	httperr.NotImplemented(w, r, "UndoCallOutcome")
}

func (stubs) GetHomeDeals(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetHomeDeals")
}

func (stubs) GetHomeDealRows(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetHomeDealRowsParams) {
	httperr.NotImplemented(w, r, "GetHomeDealRows")
}

func (stubs) GetHomeDone(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetHomeDone")
}

func (stubs) RefreshHomeReview(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RefreshHomeReview")
}

func (stubs) ListImportRuns(w nethttp.ResponseWriter, r *nethttp.Request, params importapi.ListImportRunsParams) {
	httperr.NotImplemented(w, r, "ListImportRuns")
}

func (stubs) CreateImportRun(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateImportRun")
}

func (stubs) GetImportFormat(w nethttp.ResponseWriter, r *nethttp.Request, params importapi.GetImportFormatParams) {
	httperr.NotImplemented(w, r, "GetImportFormat")
}

func (stubs) UploadImportSource(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UploadImportSource")
}

func (stubs) DownloadImportTemplate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DownloadImportTemplate")
}

func (stubs) GetImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetImportRun")
}

func (stubs) UpdateImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateImportRun")
}

func (stubs) ApproveImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ApproveImportRun")
}

func (stubs) CancelImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "CancelImportRun")
}

func (stubs) DownloadImportProblems(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params importapi.DownloadImportProblemsParams) {
	httperr.NotImplemented(w, r, "DownloadImportProblems")
}

func (stubs) GetImportRunReport(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetImportRunReport")
}

func (stubs) UndoImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UndoImportRun")
}

func (stubs) ValidateImportRun(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ValidateImportRun")
}

func (stubs) ListAgentClients(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.ListAgentClientsParams) {
	httperr.NotImplemented(w, r, "ListAgentClients")
}

func (stubs) RegisterAgentClient(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RegisterAgentClient")
}

func (stubs) DeleteAgentClient(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DeleteAgentClient")
}

func (stubs) UpdateAgentClient(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateAgentClient")
}

func (stubs) RotateAgentClientSecret(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RotateAgentClientSecret")
}

func (stubs) GetAuthenticationPolicy(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAuthenticationPolicy")
}

func (stubs) DeleteGoogleDirectory(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeleteGoogleDirectory")
}

func (stubs) GetGoogleDirectory(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetGoogleDirectory")
}

func (stubs) SetGoogleDirectory(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetGoogleDirectory")
}

func (stubs) GetInstallationConfiguration(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetInstallationConfiguration")
}

func (stubs) GetInstallationJurisdiction(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetInstallationJurisdiction")
}

func (stubs) DownloadJurisdictionDocument(w nethttp.ResponseWriter, r *nethttp.Request, documentId string) {
	httperr.NotImplemented(w, r, "DownloadJurisdictionDocument")
}

func (stubs) GetLicenseEntitlement(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetLicenseEntitlement")
}

func (stubs) CheckLicenseNow(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CheckLicenseNow")
}

func (stubs) ListOauthApps(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListOauthApps")
}

func (stubs) CheckMetaApp(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CheckMetaApp")
}

func (stubs) DeleteOauthApp(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "DeleteOauthApp")
}

func (stubs) GetOauthApp(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "GetOauthApp")
}

func (stubs) SetOauthApp(w nethttp.ResponseWriter, r *nethttp.Request, provider string) {
	httperr.NotImplemented(w, r, "SetOauthApp")
}

func (stubs) GetSeatUsage(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetSeatUsage")
}

func (stubs) GetInstallationSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetInstallationSettings")
}

func (stubs) UpdateInstallationSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateInstallationSettings")
}

func (stubs) GetFiscalYearImpact(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetFiscalYearImpact")
}

func (stubs) GetInstallationSetup(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetInstallationSetup")
}

func (stubs) GetDispactAppManifest(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetDispactAppManifest")
}

func (stubs) GetIntegrationsSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetIntegrationsSettings")
}

func (stubs) UpdateIntegrationsSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateIntegrationsSettings")
}

func (stubs) CancelIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CancelIntroRequest")
}

func (stubs) CompleteIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CompleteIntroRequest")
}

func (stubs) DecideIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DecideIntroRequest")
}

func (stubs) ReplaceIntroRequest(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReplaceIntroRequest")
}

func (stubs) ListCorpora(w nethttp.ResponseWriter, r *nethttp.Request, params knowledgeapi.ListCorporaParams) {
	httperr.NotImplemented(w, r, "ListCorpora")
}

func (stubs) CreateCorpus(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateCorpus")
}

func (stubs) ArchiveCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveCorpus")
}

func (stubs) ReadCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReadCorpus")
}

func (stubs) UpdateCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateCorpus")
}

func (stubs) AskCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AskCorpus")
}

func (stubs) ListCorpusDocuments(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListCorpusDocuments")
}

func (stubs) UploadCorpusDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UploadCorpusDocument")
}

func (stubs) RestoreCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreCorpus")
}

func (stubs) DeleteCorpusDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteCorpusDocument")
}

func (stubs) DownloadCorpusDocument(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DownloadCorpusDocument")
}

func (stubs) SuggestLabelTranslation(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SuggestLabelTranslation")
}

func (stubs) ConfirmSendWithoutLawfulBasis(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConfirmSendWithoutLawfulBasis")
}

func (stubs) ListLeadDisqualifyReasons(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListLeadDisqualifyReasons")
}

func (stubs) CreateLeadDisqualifyReason(w nethttp.ResponseWriter, r *nethttp.Request, params leadsapi.CreateLeadDisqualifyReasonParams) {
	httperr.NotImplemented(w, r, "CreateLeadDisqualifyReason")
}

func (stubs) DeleteLeadDisqualifyReason(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteLeadDisqualifyReason")
}

func (stubs) UpdateLeadDisqualifyReason(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.UpdateLeadDisqualifyReasonParams) {
	httperr.NotImplemented(w, r, "UpdateLeadDisqualifyReason")
}

func (stubs) ListLeadOrigins(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListLeadOrigins")
}

func (stubs) CreateLeadOrigin(w nethttp.ResponseWriter, r *nethttp.Request, params leadsapi.CreateLeadOriginParams) {
	httperr.NotImplemented(w, r, "CreateLeadOrigin")
}

func (stubs) DeleteLeadOrigin(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteLeadOrigin")
}

func (stubs) UpdateLeadOrigin(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.UpdateLeadOriginParams) {
	httperr.NotImplemented(w, r, "UpdateLeadOrigin")
}

func (stubs) GetLeadSignalCatalog(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetLeadSignalCatalog")
}

func (stubs) ListLeads(w nethttp.ResponseWriter, r *nethttp.Request, params leadsapi.ListLeadsParams) {
	httperr.NotImplemented(w, r, "ListLeads")
}

func (stubs) CreateLead(w nethttp.ResponseWriter, r *nethttp.Request, params leadsapi.CreateLeadParams) {
	httperr.NotImplemented(w, r, "CreateLead")
}

func (stubs) AssignLeads(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AssignLeads")
}

func (stubs) GetLeadSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetLeadSettings")
}

func (stubs) UpdateLeadSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateLeadSettings")
}

func (stubs) DisqualifyLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisqualifyLead")
}

func (stubs) GetLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetLead")
}

func (stubs) UpdateLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.UpdateLeadParams) {
	httperr.NotImplemented(w, r, "UpdateLead")
}

func (stubs) RecordLeadQualifyingEvent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RecordLeadQualifyingEvent")
}

func (stubs) RetractLeadQualifyingEvent(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, eventId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RetractLeadQualifyingEvent")
}

func (stubs) ListLeadStops(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListLeadStops")
}

func (stubs) LiftLeadSuppression(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, suppressionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "LiftLeadSuppression")
}

func (stubs) ListLeadConversationSuggestions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListLeadConversationSuggestions")
}

func (stubs) DemoteLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.DemoteLeadParams) {
	httperr.NotImplemented(w, r, "DemoteLead")
}

func (stubs) DraftLeadEmail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftLeadEmail")
}

func (stubs) LinkLeadCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "LinkLeadCompany")
}

func (stubs) ListLeadManualSignals(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListLeadManualSignals")
}

func (stubs) SetLeadManualSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetLeadManualSignal")
}

func (stubs) ClearLeadManualSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, factor leadsapi.LeadManualSignalFactor) {
	httperr.NotImplemented(w, r, "ClearLeadManualSignal")
}

func (stubs) AcceptPartnerLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.AcceptPartnerLeadParams) {
	httperr.NotImplemented(w, r, "AcceptPartnerLead")
}

func (stubs) PromoteLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.PromoteLeadParams) {
	httperr.NotImplemented(w, r, "PromoteLead")
}

func (stubs) PreviewLeadPromotion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.PreviewLeadPromotionParams) {
	httperr.NotImplemented(w, r, "PreviewLeadPromotion")
}

func (stubs) QualifyLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.QualifyLeadParams) {
	httperr.NotImplemented(w, r, "QualifyLead")
}

func (stubs) ReopenLead(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.ReopenLeadParams) {
	httperr.NotImplemented(w, r, "ReopenLead")
}

func (stubs) ExplainLeadScore(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params leadsapi.ExplainLeadScoreParams) {
	httperr.NotImplemented(w, r, "ExplainLeadScore")
}

func (stubs) ListLegalEntities(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.ListLegalEntitiesParams) {
	httperr.NotImplemented(w, r, "ListLegalEntities")
}

func (stubs) CreateLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateLegalEntity")
}

func (stubs) GetLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetLegalEntity")
}

func (stubs) UpdateLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.UpdateLegalEntityParams) {
	httperr.NotImplemented(w, r, "UpdateLegalEntity")
}

func (stubs) ArchiveLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.ArchiveLegalEntityParams) {
	httperr.NotImplemented(w, r, "ArchiveLegalEntity")
}

func (stubs) DeleteLegalEntityLogo(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.DeleteLegalEntityLogoParams) {
	httperr.NotImplemented(w, r, "DeleteLegalEntityLogo")
}

func (stubs) UploadLegalEntityLogo(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.UploadLegalEntityLogoParams) {
	httperr.NotImplemented(w, r, "UploadLegalEntityLogo")
}

func (stubs) GetLegalEntityLogo(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetLegalEntityLogo")
}

func (stubs) ListLegalEntityMembers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListLegalEntityMembers")
}

func (stubs) AssignLegalEntityMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AssignLegalEntityMember")
}

func (stubs) RestoreLegalEntity(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params companiesapi.RestoreLegalEntityParams) {
	httperr.NotImplemented(w, r, "RestoreLegalEntity")
}

func (stubs) ListLegalReviews(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListLegalReviewsParams) {
	httperr.NotImplemented(w, r, "ListLegalReviews")
}

func (stubs) GetLegalReviewSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetLegalReviewSettings")
}

func (stubs) UpdateLegalReviewSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateLegalReviewSettings")
}

func (stubs) GetLegalReview(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetLegalReview")
}

func (stubs) DecideLegalReview(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DecideLegalReview")
}

func (stubs) WithdrawLegalReview(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawLegalReview")
}

func (stubs) ListLinkSuggestions(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListLinkSuggestions")
}

func (stubs) AcceptLinkSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcceptLinkSuggestion")
}

func (stubs) RejectLinkSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RejectLinkSuggestion")
}

func (stubs) ListLinkTypes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListLinkTypes")
}

func (stubs) DescribeListFilters(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeListFilters")
}

func (stubs) ListLists(w nethttp.ResponseWriter, r *nethttp.Request, params listsapi.ListListsParams) {
	httperr.NotImplemented(w, r, "ListLists")
}

func (stubs) CreateList(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateList")
}

func (stubs) ArchiveList(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveList")
}

func (stubs) GetList(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetList")
}

func (stubs) UpdateList(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateList")
}

func (stubs) ListListHistory(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params listsapi.ListListHistoryParams) {
	httperr.NotImplemented(w, r, "ListListHistory")
}

func (stubs) ListListMembers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params listsapi.ListListMembersParams) {
	httperr.NotImplemented(w, r, "ListListMembers")
}

func (stubs) AddListMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AddListMember")
}

func (stubs) RemoveListMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RemoveListMember")
}

func (stubs) RestoreListMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreListMember")
}

func (stubs) ExplainListMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, recordId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ExplainListMember")
}

func (stubs) RestoreList(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreList")
}

func (stubs) VisitList(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "VisitList")
}

func (stubs) ListLossReasons(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListLossReasons")
}

func (stubs) CreateLossReason(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.CreateLossReasonParams) {
	httperr.NotImplemented(w, r, "CreateLossReason")
}

func (stubs) ListLegacyLossReasons(w nethttp.ResponseWriter, r *nethttp.Request, params dealsapi.ListLegacyLossReasonsParams) {
	httperr.NotImplemented(w, r, "ListLegacyLossReasons")
}

func (stubs) ApplyLegacyLossReasons(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ApplyLegacyLossReasons")
}

func (stubs) DecideLegacyLossReason(w nethttp.ResponseWriter, r *nethttp.Request, textHash string, params dealsapi.DecideLegacyLossReasonParams) {
	httperr.NotImplemented(w, r, "DecideLegacyLossReason")
}

func (stubs) UpdateLossReason(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params dealsapi.UpdateLossReasonParams) {
	httperr.NotImplemented(w, r, "UpdateLossReason")
}

func (stubs) GetMagic(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetMagicParams) {
	httperr.NotImplemented(w, r, "GetMagic")
}

func (stubs) GetMagicLineRecords(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params briefapi.GetMagicLineRecordsParams) {
	httperr.NotImplemented(w, r, "GetMagicLineRecords")
}

func (stubs) GetMailDraft(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.GetMailDraftParams) {
	httperr.NotImplemented(w, r, "GetMailDraft")
}

func (stubs) SaveMailDraft(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.SaveMailDraftParams) {
	httperr.NotImplemented(w, r, "SaveMailDraft")
}

func (stubs) DiscardMailDraft(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DiscardMailDraft")
}

func (stubs) GetCurrentPrincipal(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.GetCurrentPrincipalParams) {
	httperr.NotImplemented(w, r, "GetCurrentPrincipal")
}

func (stubs) ListMyAgentGrants(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListMyAgentGrants")
}

func (stubs) SetMyAgentGrant(w nethttp.ResponseWriter, r *nethttp.Request, spec agentsapi.ScheduledAgentName) {
	httperr.NotImplemented(w, r, "SetMyAgentGrant")
}

func (stubs) GetMyAiActivity(w nethttp.ResponseWriter, r *nethttp.Request, params aiapi.GetMyAiActivityParams) {
	httperr.NotImplemented(w, r, "GetMyAiActivity")
}

func (stubs) GetMyAiTaskInstruction(w nethttp.ResponseWriter, r *nethttp.Request, task string) {
	httperr.NotImplemented(w, r, "GetMyAiTaskInstruction")
}

func (stubs) SaveMyAiTaskInstruction(w nethttp.ResponseWriter, r *nethttp.Request, task string) {
	httperr.NotImplemented(w, r, "SaveMyAiTaskInstruction")
}

func (stubs) ListApprovalPreferences(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListApprovalPreferences")
}

func (stubs) UpdateApprovalPreference(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateApprovalPreference")
}

func (stubs) DeleteMyAvatar(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeleteMyAvatar")
}

func (stubs) UploadMyAvatar(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UploadMyAvatar")
}

func (stubs) GetMyBriefDelivery(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyBriefDelivery")
}

func (stubs) SaveMyBriefDelivery(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyBriefDelivery")
}

func (stubs) ListMyChatIdentities(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListMyChatIdentities")
}

func (stubs) RemoveMyChatIdentity(w nethttp.ResponseWriter, r *nethttp.Request, network string) {
	httperr.NotImplemented(w, r, "RemoveMyChatIdentity")
}

func (stubs) StartMyChatVerification(w nethttp.ResponseWriter, r *nethttp.Request, network string) {
	httperr.NotImplemented(w, r, "StartMyChatVerification")
}

func (stubs) CancelMyChatVerification(w nethttp.ResponseWriter, r *nethttp.Request, network string) {
	httperr.NotImplemented(w, r, "CancelMyChatVerification")
}

func (stubs) SaveMyDisplayName(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyDisplayName")
}

func (stubs) GetDraftNotes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetDraftNotes")
}

func (stubs) GetMyEmailSignature(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyEmailSignature")
}

func (stubs) SaveMyEmailSignature(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyEmailSignature")
}

func (stubs) GetMyGmailSignature(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyGmailSignature")
}

func (stubs) SaveMyGreetingName(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyGreetingName")
}

func (stubs) GetMyLinkedInAccount(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyLinkedInAccount")
}

func (stubs) SaveMyLinkedInAccount(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyLinkedInAccount")
}

func (stubs) ImportLinkedInConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ImportLinkedInConnections")
}

func (stubs) GetMyLinkedInReach(w nethttp.ResponseWriter, r *nethttp.Request, params contactsapi.GetMyLinkedInReachParams) {
	httperr.NotImplemented(w, r, "GetMyLinkedInReach")
}

func (stubs) SaveMyLocale(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyLocale")
}

func (stubs) DisableMyMfa(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DisableMyMfa")
}

func (stubs) GetMyMfa(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyMfa")
}

func (stubs) StartMyTotpEnrolment(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "StartMyTotpEnrolment")
}

func (stubs) ConfirmMyTotp(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConfirmMyTotp")
}

func (stubs) ListNotificationPreferences(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListNotificationPreferences")
}

func (stubs) SaveNotificationPreference(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveNotificationPreference")
}

func (stubs) ListMySessions(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListMySessions")
}

func (stubs) RevokeMySession(w nethttp.ResponseWriter, r *nethttp.Request, sessionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevokeMySession")
}

func (stubs) SaveMyTimezone(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyTimezone")
}

func (stubs) GetMyWorkingHours(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMyWorkingHours")
}

func (stubs) SaveMyWorkingHours(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SaveMyWorkingHours")
}

func (stubs) PrepForMeeting(w nethttp.ResponseWriter, r *nethttp.Request, params searchapi.PrepForMeetingParams) {
	httperr.NotImplemented(w, r, "PrepForMeeting")
}

func (stubs) ConnectDispactParticipant(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectDispactParticipant")
}

func (stubs) GetMessengerService(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetMessengerService")
}

func (stubs) SelectMessengerService(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SelectMessengerService")
}

func (stubs) DisconnectMessengerService(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider) {
	httperr.NotImplemented(w, r, "DisconnectMessengerService")
}

func (stubs) MessengerOAuthCallback(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, params connectorsapi.MessengerOAuthCallbackParams) {
	httperr.NotImplemented(w, r, "MessengerOAuthCallback")
}

func (stubs) ConnectMessenger(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider) {
	httperr.NotImplemented(w, r, "ConnectMessenger")
}

func (stubs) DisconnectMessengerIdentity(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider) {
	httperr.NotImplemented(w, r, "DisconnectMessengerIdentity")
}

func (stubs) GetMessengerIdentity(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider) {
	httperr.NotImplemented(w, r, "GetMessengerIdentity")
}

func (stubs) GetMessengerSetup(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider) {
	httperr.NotImplemented(w, r, "GetMessengerSetup")
}

func (stubs) GetMessengerAttempt(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, requestId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetMessengerAttempt")
}

func (stubs) ListMessengerChannels(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, params connectorsapi.ListMessengerChannelsParams) {
	httperr.NotImplemented(w, r, "ListMessengerChannels")
}

func (stubs) GetMessengerConversation(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, params connectorsapi.GetMessengerConversationParams) {
	httperr.NotImplemented(w, r, "GetMessengerConversation")
}

func (stubs) OpenMessengerConversation(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "OpenMessengerConversation")
}

func (stubs) ListMessengerMembers(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, params connectorsapi.ListMessengerMembersParams) {
	httperr.NotImplemented(w, r, "ListMessengerMembers")
}

func (stubs) GetMessengerMessages(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id, params connectorsapi.GetMessengerMessagesParams) {
	httperr.NotImplemented(w, r, "GetMessengerMessages")
}

func (stubs) SendMessengerMessage(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SendMessengerMessage")
}

func (stubs) DraftMessengerOutcome(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DraftMessengerOutcome")
}

func (stubs) GetMessengerTeam(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.MessengerProvider, recordType connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetMessengerTeam")
}

func (stubs) ListNotices(w nethttp.ResponseWriter, r *nethttp.Request, params noticesapi.ListNoticesParams) {
	httperr.NotImplemented(w, r, "ListNotices")
}

func (stubs) RaiseNotice(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RaiseNotice")
}

func (stubs) MarkAllNoticesRead(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "MarkAllNoticesRead")
}

func (stubs) UndoMarkAllNoticesRead(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UndoMarkAllNoticesRead")
}

func (stubs) MarkNoticeRead(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "MarkNoticeRead")
}

func (stubs) GetConsentRequest(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.GetConsentRequestParams) {
	httperr.NotImplemented(w, r, "GetConsentRequest")
}

func (stubs) ListOfferTemplates(w nethttp.ResponseWriter, r *nethttp.Request, params offersapi.ListOfferTemplatesParams) {
	httperr.NotImplemented(w, r, "ListOfferTemplates")
}

func (stubs) CreateOfferTemplate(w nethttp.ResponseWriter, r *nethttp.Request, params offersapi.CreateOfferTemplateParams) {
	httperr.NotImplemented(w, r, "CreateOfferTemplate")
}

func (stubs) ArchiveOfferTemplate(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.ArchiveOfferTemplateParams) {
	httperr.NotImplemented(w, r, "ArchiveOfferTemplate")
}

func (stubs) GetOfferTemplate(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetOfferTemplate")
}

func (stubs) UpdateOfferTemplate(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.UpdateOfferTemplateParams) {
	httperr.NotImplemented(w, r, "UpdateOfferTemplate")
}

func (stubs) ArchiveOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.ArchiveOfferParams) {
	httperr.NotImplemented(w, r, "ArchiveOffer")
}

func (stubs) GetOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetOffer")
}

func (stubs) UpdateOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.UpdateOfferParams) {
	httperr.NotImplemented(w, r, "UpdateOffer")
}

func (stubs) AcceptOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.AcceptOfferParams) {
	httperr.NotImplemented(w, r, "AcceptOffer")
}

func (stubs) AddOfferLineItem(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AddOfferLineItem")
}

func (stubs) RemoveOfferLineItem(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, lineItemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RemoveOfferLineItem")
}

func (stubs) UpdateOfferLineItem(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, lineItemId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateOfferLineItem")
}

func (stubs) DownloadOfferPdf(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DownloadOfferPdf")
}

func (stubs) RefreshOfferFromDeal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.RefreshOfferFromDealParams) {
	httperr.NotImplemented(w, r, "RefreshOfferFromDeal")
}

func (stubs) RegenerateOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.RegenerateOfferParams) {
	httperr.NotImplemented(w, r, "RegenerateOffer")
}

func (stubs) RejectOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.RejectOfferParams) {
	httperr.NotImplemented(w, r, "RejectOffer")
}

func (stubs) RenderOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.RenderOfferParams) {
	httperr.NotImplemented(w, r, "RenderOffer")
}

func (stubs) SendOffer(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.SendOfferParams) {
	httperr.NotImplemented(w, r, "SendOffer")
}

func (stubs) MessageOnboardingCompany(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "MessageOnboardingCompany")
}

func (stubs) GetOnboardingCompanyProposal(w nethttp.ResponseWriter, r *nethttp.Request, params companiesapi.GetOnboardingCompanyProposalParams) {
	httperr.NotImplemented(w, r, "GetOnboardingCompanyProposal")
}

func (stubs) GetOnboardingState(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.GetOnboardingStateParams) {
	httperr.NotImplemented(w, r, "GetOnboardingState")
}

func (stubs) PutOnboardingState(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.PutOnboardingStateParams) {
	httperr.NotImplemented(w, r, "PutOnboardingState")
}

func (stubs) GetAgentOpenAPIDocument(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetAgentOpenAPIDocument")
}

func (stubs) ListPartnerStages(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListPartnerStages")
}

func (stubs) CreatePartnerStage(w nethttp.ResponseWriter, r *nethttp.Request, params partnersapi.CreatePartnerStageParams) {
	httperr.NotImplemented(w, r, "CreatePartnerStage")
}

func (stubs) DeletePartnerStage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeletePartnerStage")
}

func (stubs) UpdatePartnerStage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params partnersapi.UpdatePartnerStageParams) {
	httperr.NotImplemented(w, r, "UpdatePartnerStage")
}

func (stubs) ListPartners(w nethttp.ResponseWriter, r *nethttp.Request, params partnersapi.ListPartnersParams) {
	httperr.NotImplemented(w, r, "ListPartners")
}

func (stubs) ListPassports(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListPassports")
}

func (stubs) IssuePassport(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "IssuePassport")
}

func (stubs) RevokePassport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RevokePassport")
}

func (stubs) ReleasePassportAppBinding(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReleasePassportAppBinding")
}

func (stubs) SetPassportAreas(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetPassportAreas")
}

func (stubs) ListPipelines(w nethttp.ResponseWriter, r *nethttp.Request, params pipelinesapi.ListPipelinesParams) {
	httperr.NotImplemented(w, r, "ListPipelines")
}

func (stubs) CreatePipeline(w nethttp.ResponseWriter, r *nethttp.Request, params pipelinesapi.CreatePipelineParams) {
	httperr.NotImplemented(w, r, "CreatePipeline")
}

func (stubs) ReorderPipelines(w nethttp.ResponseWriter, r *nethttp.Request, params pipelinesapi.ReorderPipelinesParams) {
	httperr.NotImplemented(w, r, "ReorderPipelines")
}

func (stubs) ArchivePipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.ArchivePipelineParams) {
	httperr.NotImplemented(w, r, "ArchivePipeline")
}

func (stubs) GetPipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetPipeline")
}

func (stubs) UpdatePipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.UpdatePipelineParams) {
	httperr.NotImplemented(w, r, "UpdatePipeline")
}

func (stubs) RestorePipeline(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestorePipeline")
}

func (stubs) ReorderStages(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.ReorderStagesParams) {
	httperr.NotImplemented(w, r, "ReorderStages")
}

func (stubs) GetControllerParticulars(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetControllerParticulars")
}

func (stubs) SetControllerParticulars(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetControllerParticulars")
}

func (stubs) ListNoticeCaseReviews(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListNoticeCaseReviewsParams) {
	httperr.NotImplemented(w, r, "ListNoticeCaseReviews")
}

func (stubs) GetNoticeCaseReview(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetNoticeCaseReview")
}

func (stubs) AssignNoticeCaseReview(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AssignNoticeCaseReview")
}

func (stubs) GetNoticeSourceEvidence(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params complianceapi.GetNoticeSourceEvidenceParams) {
	httperr.NotImplemented(w, r, "GetNoticeSourceEvidence")
}

func (stubs) AssessNoticeSource(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AssessNoticeSource")
}

func (stubs) PreviewNoticeSource(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "PreviewNoticeSource")
}

func (stubs) ListNoticeCases(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListNoticeCasesParams) {
	httperr.NotImplemented(w, r, "ListNoticeCases")
}

func (stubs) GetNoticeCase(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetNoticeCase")
}

func (stubs) AssignNoticeCase(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AssignNoticeCase")
}

func (stubs) ExcuseNoticeCase(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ExcuseNoticeCase")
}

func (stubs) GetRetainedEmailSignature(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetRetainedEmailSignature")
}

func (stubs) SaveRetainedEmailSignature(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "SaveRetainedEmailSignature")
}

func (stubs) ListProducts(w nethttp.ResponseWriter, r *nethttp.Request, params offersapi.ListProductsParams) {
	httperr.NotImplemented(w, r, "ListProducts")
}

func (stubs) CreateProduct(w nethttp.ResponseWriter, r *nethttp.Request, params offersapi.CreateProductParams) {
	httperr.NotImplemented(w, r, "CreateProduct")
}

func (stubs) ArchiveProduct(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.ArchiveProductParams) {
	httperr.NotImplemented(w, r, "ArchiveProduct")
}

func (stubs) GetProduct(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetProduct")
}

func (stubs) UpdateProduct(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params offersapi.UpdateProductParams) {
	httperr.NotImplemented(w, r, "UpdateProduct")
}

func (stubs) ListProductTranslations(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListProductTranslations")
}

func (stubs) DeleteProductTranslation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, language string) {
	httperr.NotImplemented(w, r, "DeleteProductTranslation")
}

func (stubs) PutProductTranslation(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, language string) {
	httperr.NotImplemented(w, r, "PutProductTranslation")
}

func (stubs) ListProjects(w nethttp.ResponseWriter, r *nethttp.Request, params projectsapi.ListProjectsParams) {
	httperr.NotImplemented(w, r, "ListProjects")
}

func (stubs) CreateProject(w nethttp.ResponseWriter, r *nethttp.Request, params projectsapi.CreateProjectParams) {
	httperr.NotImplemented(w, r, "CreateProject")
}

func (stubs) GetProjectKeyPreview(w nethttp.ResponseWriter, r *nethttp.Request, params projectsapi.GetProjectKeyPreviewParams) {
	httperr.NotImplemented(w, r, "GetProjectKeyPreview")
}

func (stubs) TransferProjectOwnership(w nethttp.ResponseWriter, r *nethttp.Request, params projectsapi.TransferProjectOwnershipParams) {
	httperr.NotImplemented(w, r, "TransferProjectOwnership")
}

func (stubs) ArchiveProject(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.ArchiveProjectParams) {
	httperr.NotImplemented(w, r, "ArchiveProject")
}

func (stubs) GetProject(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetProject")
}

func (stubs) UpdateProject(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.UpdateProjectParams) {
	httperr.NotImplemented(w, r, "UpdateProject")
}

func (stubs) GetProject360(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetProject360")
}

func (stubs) AdvanceProjectPhase(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.AdvanceProjectPhaseParams) {
	httperr.NotImplemented(w, r, "AdvanceProjectPhase")
}

func (stubs) SetProjectCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.SetProjectCompanyParams) {
	httperr.NotImplemented(w, r, "SetProjectCompany")
}

func (stubs) RemoveProjectCompany(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, companyId openapi_types.UUID, params projectsapi.RemoveProjectCompanyParams) {
	httperr.NotImplemented(w, r, "RemoveProjectCompany")
}

func (stubs) PrepareProjectHandoff(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PrepareProjectHandoff")
}

func (stubs) ListProjectHealthAssessments(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.ListProjectHealthAssessmentsParams) {
	httperr.NotImplemented(w, r, "ListProjectHealthAssessments")
}

func (stubs) CreateProjectHealthAssessment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.CreateProjectHealthAssessmentParams) {
	httperr.NotImplemented(w, r, "CreateProjectHealthAssessment")
}

func (stubs) CorrectProjectHealthAssessment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, assessmentId openapi_types.UUID, params projectsapi.CorrectProjectHealthAssessmentParams) {
	httperr.NotImplemented(w, r, "CorrectProjectHealthAssessment")
}

func (stubs) UndoProjectHealthAssessment(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, assessmentId openapi_types.UUID, params projectsapi.UndoProjectHealthAssessmentParams) {
	httperr.NotImplemented(w, r, "UndoProjectHealthAssessment")
}

func (stubs) ListProjectStakeholders(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListProjectStakeholders")
}

func (stubs) SetProjectStakeholder(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params projectsapi.SetProjectStakeholderParams) {
	httperr.NotImplemented(w, r, "SetProjectStakeholder")
}

func (stubs) RemoveProjectStakeholder(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, contactId openapi_types.UUID, params projectsapi.RemoveProjectStakeholderParams) {
	httperr.NotImplemented(w, r, "RemoveProjectStakeholder")
}

func (stubs) ListProviderConnections(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListProviderConnections")
}

func (stubs) DisconnectProvider(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.Provider) {
	httperr.NotImplemented(w, r, "DisconnectProvider")
}

func (stubs) UpdateProviderConnection(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.Provider, params integrationsapi.UpdateProviderConnectionParams) {
	httperr.NotImplemented(w, r, "UpdateProviderConnection")
}

func (stubs) ConnectProvider(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.Provider, params integrationsapi.ConnectProviderParams) {
	httperr.NotImplemented(w, r, "ConnectProvider")
}

func (stubs) DeleteProviderData(w nethttp.ResponseWriter, r *nethttp.Request, provider commonapi.Provider) {
	httperr.NotImplemented(w, r, "DeleteProviderData")
}

func (stubs) GetPublicBookingCompanyLogo(w nethttp.ResponseWriter, r *nethttp.Request, params publicapi.GetPublicBookingCompanyLogoParams) {
	httperr.NotImplemented(w, r, "GetPublicBookingCompanyLogo")
}

func (stubs) BookPublicMeeting(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string, params publicapi.BookPublicMeetingParams) {
	httperr.NotImplemented(w, r, "BookPublicMeeting")
}

func (stubs) GetPublicAvailability(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string, params publicapi.GetPublicAvailabilityParams) {
	httperr.NotImplemented(w, r, "GetPublicAvailability")
}

func (stubs) GetPublicBookingPreview(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string, params publicapi.GetPublicBookingPreviewParams) {
	httperr.NotImplemented(w, r, "GetPublicBookingPreview")
}

func (stubs) GetPublicSchedulingProfile(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string, params publicapi.GetPublicSchedulingProfileParams) {
	httperr.NotImplemented(w, r, "GetPublicSchedulingProfile")
}

func (stubs) RequestBookingReturn(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string) {
	httperr.NotImplemented(w, r, "RequestBookingReturn")
}

func (stubs) ConfirmBookingReturn(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string) {
	httperr.NotImplemented(w, r, "ConfirmBookingReturn")
}

func (stubs) PreviewBookingReturn(w nethttp.ResponseWriter, r *nethttp.Request, hostSlug string) {
	httperr.NotImplemented(w, r, "PreviewBookingReturn")
}

func (stubs) GetConfirmDetails(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "GetConfirmDetails")
}

func (stubs) SubmitConfirmDetails(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "SubmitConfirmDetails")
}

func (stubs) SubmitWebForm(w nethttp.ResponseWriter, r *nethttp.Request, formKey string) {
	httperr.NotImplemented(w, r, "SubmitWebForm")
}

func (stubs) GetPublicMeetingInvitation(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "GetPublicMeetingInvitation")
}

func (stubs) ChangePublicMeetingInvitation(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "ChangePublicMeetingInvitation")
}

func (stubs) GetPublicMeetingAvailability(w nethttp.ResponseWriter, r *nethttp.Request, token string, params publicapi.GetPublicMeetingAvailabilityParams) {
	httperr.NotImplemented(w, r, "GetPublicMeetingAvailability")
}

func (stubs) GetPreferenceCenter(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "GetPreferenceCenter")
}

func (stubs) UpdatePreferences(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "UpdatePreferences")
}

func (stubs) PublicStopContact(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "PublicStopContact")
}

func (stubs) OneClickUnsubscribe(w nethttp.ResponseWriter, r *nethttp.Request, token string, params publicapi.OneClickUnsubscribeParams) {
	httperr.NotImplemented(w, r, "OneClickUnsubscribe")
}

func (stubs) GetPublicMeetingProposal(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "GetPublicMeetingProposal")
}

func (stubs) AcceptPublicMeetingProposal(w nethttp.ResponseWriter, r *nethttp.Request, token string) {
	httperr.NotImplemented(w, r, "AcceptPublicMeetingProposal")
}

func (stubs) GetPublicProposalAvailability(w nethttp.ResponseWriter, r *nethttp.Request, token string, params publicapi.GetPublicProposalAvailabilityParams) {
	httperr.NotImplemented(w, r, "GetPublicProposalAvailability")
}

func (stubs) GetPublicRecordPreview(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetPublicRecordPreview")
}

func (stubs) ListBuyerRoomDocuments(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListBuyerRoomDocuments")
}

func (stubs) DownloadBuyerRoomDocument(w nethttp.ResponseWriter, r *nethttp.Request, documentId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DownloadBuyerRoomDocument")
}

func (stubs) ExchangeDealRoomCredential(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ExchangeDealRoomCredential")
}

func (stubs) RequestDealRoomLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RequestDealRoomLink")
}

func (stubs) GetBuyerRoom(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetBuyerRoom")
}

func (stubs) PeekDealRoomCredential(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PeekDealRoomCredential")
}

func (stubs) SignOutBuyerRoom(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SignOutBuyerRoom")
}

func (stubs) StopDealRoomUpdates(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "StopDealRoomUpdates")
}

func (stubs) ListBuyerRoomThreads(w nethttp.ResponseWriter, r *nethttp.Request, params publicapi.ListBuyerRoomThreadsParams) {
	httperr.NotImplemented(w, r, "ListBuyerRoomThreads")
}

func (stubs) OpenBuyerRoomThread(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "OpenBuyerRoomThread")
}

func (stubs) ReplyBuyerRoomThread(w nethttp.ResponseWriter, r *nethttp.Request, threadId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ReplyBuyerRoomThread")
}

func (stubs) DescribeQueryVocabulary(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeQueryVocabulary")
}

func (stubs) DescribeReadViews(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeReadViews")
}

func (stubs) ResolveRecipientCountries(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ResolveRecipientCountries")
}

func (stubs) DescribeRecordFields(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DescribeRecordFields")
}

func (stubs) ListRecordGrants(w nethttp.ResponseWriter, r *nethttp.Request, params accessapi.ListRecordGrantsParams) {
	httperr.NotImplemented(w, r, "ListRecordGrants")
}

func (stubs) CreateRecordGrant(w nethttp.ResponseWriter, r *nethttp.Request, params accessapi.CreateRecordGrantParams) {
	httperr.NotImplemented(w, r, "CreateRecordGrant")
}

func (stubs) RevokeRecordGrant(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params accessapi.RevokeRecordGrantParams) {
	httperr.NotImplemented(w, r, "RevokeRecordGrant")
}

func (stubs) ListRecordKinds(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListRecordKinds")
}

func (stubs) ListRecordLinks(w nethttp.ResponseWriter, r *nethttp.Request, params linksapi.ListRecordLinksParams) {
	httperr.NotImplemented(w, r, "ListRecordLinks")
}

func (stubs) CreateRecordLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateRecordLink")
}

func (stubs) DeleteRecordLink(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteRecordLink")
}

func (stubs) ListRecordRoles(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListRecordRoles")
}

func (stubs) CreateRecordRole(w nethttp.ResponseWriter, r *nethttp.Request, params assignmentsapi.CreateRecordRoleParams) {
	httperr.NotImplemented(w, r, "CreateRecordRole")
}

func (stubs) UpdateRecordRole(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params assignmentsapi.UpdateRecordRoleParams) {
	httperr.NotImplemented(w, r, "UpdateRecordRole")
}

func (stubs) ReadRecordReferences(w nethttp.ResponseWriter, r *nethttp.Request, params linksapi.ReadRecordReferencesParams) {
	httperr.NotImplemented(w, r, "ReadRecordReferences")
}

func (stubs) GetRecordLists(w nethttp.ResponseWriter, r *nethttp.Request, entityType string, entityId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetRecordLists")
}

func (stubs) GetRecordTags(w nethttp.ResponseWriter, r *nethttp.Request, entityType string, entityId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetRecordTags")
}

func (stubs) GetRecordContext(w nethttp.ResponseWriter, r *nethttp.Request, entityType string, id commonapi.Id, params searchapi.GetRecordContextParams) {
	httperr.NotImplemented(w, r, "GetRecordContext")
}

func (stubs) GetRecordHistory(w nethttp.ResponseWriter, r *nethttp.Request, entityType string, id commonapi.Id, params complianceapi.GetRecordHistoryParams) {
	httperr.NotImplemented(w, r, "GetRecordHistory")
}

func (stubs) RestoreRecordChange(w nethttp.ResponseWriter, r *nethttp.Request, entityType string, id commonapi.Id, auditId openapi_types.UUID, params complianceapi.RestoreRecordChangeParams) {
	httperr.NotImplemented(w, r, "RestoreRecordChange")
}

func (stubs) ClaimRecord(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.ClaimRecordParams) {
	httperr.NotImplemented(w, r, "ClaimRecord")
}

func (stubs) WithdrawEditAccessRequest(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawEditAccessRequest")
}

func (stubs) GetEditAccessRequest(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.GetEditAccessRequestParams) {
	httperr.NotImplemented(w, r, "GetEditAccessRequest")
}

func (stubs) RequestEditAccess(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.RequestEditAccessParams) {
	httperr.NotImplemented(w, r, "RequestEditAccess")
}

func (stubs) WithdrawOwnershipOffer(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawOwnershipOffer")
}

func (stubs) GetOwnershipOffer(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.GetOwnershipOfferParams) {
	httperr.NotImplemented(w, r, "GetOwnershipOffer")
}

func (stubs) OfferOwnershipTransfer(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.OfferOwnershipTransferParams) {
	httperr.NotImplemented(w, r, "OfferOwnershipTransfer")
}

func (stubs) ListOwnershipOfferCandidates(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListOwnershipOfferCandidates")
}

func (stubs) WithdrawOwnershipRequest(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id) {
	httperr.NotImplemented(w, r, "WithdrawOwnershipRequest")
}

func (stubs) GetOwnershipRequest(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.GetOwnershipRequestParams) {
	httperr.NotImplemented(w, r, "GetOwnershipRequest")
}

func (stubs) RequestOwnershipTransfer(w nethttp.ResponseWriter, r *nethttp.Request, recordType string, id commonapi.Id, params identityapi.RequestOwnershipTransferParams) {
	httperr.NotImplemented(w, r, "RequestOwnershipTransfer")
}

func (stubs) ListRecordAssignments(w nethttp.ResponseWriter, r *nethttp.Request, recordType assignmentsapi.AssignmentRecordType, recordId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ListRecordAssignments")
}

func (stubs) CreateRecordAssignment(w nethttp.ResponseWriter, r *nethttp.Request, recordType assignmentsapi.AssignmentRecordType, recordId openapi_types.UUID, params assignmentsapi.CreateRecordAssignmentParams) {
	httperr.NotImplemented(w, r, "CreateRecordAssignment")
}

func (stubs) ListRelationships(w nethttp.ResponseWriter, r *nethttp.Request, params relationshipsapi.ListRelationshipsParams) {
	httperr.NotImplemented(w, r, "ListRelationships")
}

func (stubs) CreateRelationship(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateRelationship")
}

func (stubs) ArchiveRelationship(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params relationshipsapi.ArchiveRelationshipParams) {
	httperr.NotImplemented(w, r, "ArchiveRelationship")
}

func (stubs) UpdateRelationship(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params relationshipsapi.UpdateRelationshipParams) {
	httperr.NotImplemented(w, r, "UpdateRelationship")
}

func (stubs) RunReport(w nethttp.ResponseWriter, r *nethttp.Request, report string) {
	httperr.NotImplemented(w, r, "RunReport")
}

func (stubs) ExplainReport(w nethttp.ResponseWriter, r *nethttp.Request, report string, params reportsapi.ExplainReportParams) {
	httperr.NotImplemented(w, r, "ExplainReport")
}

func (stubs) ListRetentionPolicies(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListRetentionPolicies")
}

func (stubs) CreateRetentionPolicy(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateRetentionPolicy")
}

func (stubs) DeleteRetentionPolicy(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeleteRetentionPolicy")
}

func (stubs) UpdateRetentionPolicy(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateRetentionPolicy")
}

func (stubs) ListArchivedActivities(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListArchivedActivitiesParams) {
	httperr.NotImplemented(w, r, "ListArchivedActivities")
}

func (stubs) DeleteArchivedActivities(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.DeleteArchivedActivitiesParams) {
	httperr.NotImplemented(w, r, "DeleteArchivedActivities")
}

func (stubs) ListLegalHolds(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListLegalHoldsParams) {
	httperr.NotImplemented(w, r, "ListLegalHolds")
}

func (stubs) LiftLegalHold(w nethttp.ResponseWriter, r *nethttp.Request, entityType complianceapi.HeldEntityType, recordId openapi_types.UUID, params complianceapi.LiftLegalHoldParams) {
	httperr.NotImplemented(w, r, "LiftLegalHold")
}

func (stubs) PlaceLegalHold(w nethttp.ResponseWriter, r *nethttp.Request, entityType complianceapi.HeldEntityType, recordId openapi_types.UUID, params complianceapi.PlaceLegalHoldParams) {
	httperr.NotImplemented(w, r, "PlaceLegalHold")
}

func (stubs) ListRestrictedActivities(w nethttp.ResponseWriter, r *nethttp.Request, params complianceapi.ListRestrictedActivitiesParams) {
	httperr.NotImplemented(w, r, "ListRestrictedActivities")
}

func (stubs) PinActivityToFloor(w nethttp.ResponseWriter, r *nethttp.Request, activityId openapi_types.UUID, params complianceapi.PinActivityToFloorParams) {
	httperr.NotImplemented(w, r, "PinActivityToFloor")
}

func (stubs) ReleaseRestrictedActivity(w nethttp.ResponseWriter, r *nethttp.Request, activityId openapi_types.UUID, params complianceapi.ReleaseRestrictedActivityParams) {
	httperr.NotImplemented(w, r, "ReleaseRestrictedActivity")
}

func (stubs) GetRetentionSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetRetentionSettings")
}

func (stubs) UpdateRetentionSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "UpdateRetentionSettings")
}

func (stubs) RewriteText(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RewriteText")
}

func (stubs) ListRoles(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.ListRolesParams) {
	httperr.NotImplemented(w, r, "ListRoles")
}

func (stubs) CreateRole(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateRole")
}

func (stubs) UpdateRole(w nethttp.ResponseWriter, r *nethttp.Request, key string, params identityapi.UpdateRoleParams) {
	httperr.NotImplemented(w, r, "UpdateRole")
}

func (stubs) ArchiveRole(w nethttp.ResponseWriter, r *nethttp.Request, key string) {
	httperr.NotImplemented(w, r, "ArchiveRole")
}

func (stubs) SetRoleObjectGrant(w nethttp.ResponseWriter, r *nethttp.Request, key string, object string, params identityapi.SetRoleObjectGrantParams) {
	httperr.NotImplemented(w, r, "SetRoleObjectGrant")
}

func (stubs) RestoreRole(w nethttp.ResponseWriter, r *nethttp.Request, key string) {
	httperr.NotImplemented(w, r, "RestoreRole")
}

func (stubs) RestoreRoleGrants(w nethttp.ResponseWriter, r *nethttp.Request, key string, params identityapi.RestoreRoleGrantsParams) {
	httperr.NotImplemented(w, r, "RestoreRoleGrants")
}

func (stubs) DescribeRouterActions(w nethttp.ResponseWriter, r *nethttp.Request, params searchapi.DescribeRouterActionsParams) {
	httperr.NotImplemented(w, r, "DescribeRouterActions")
}

func (stubs) ListScheduledSends(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListScheduledSendsParams) {
	httperr.NotImplemented(w, r, "ListScheduledSends")
}

func (stubs) ListScheduledSendHistory(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListScheduledSendHistoryParams) {
	httperr.NotImplemented(w, r, "ListScheduledSendHistory")
}

func (stubs) ListScheduledSendChecks(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListScheduledSendChecks")
}

func (stubs) GetScheduledSend(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetScheduledSend")
}

func (stubs) RescheduleScheduledSend(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params activitiesapi.RescheduleScheduledSendParams) {
	httperr.NotImplemented(w, r, "RescheduleScheduledSend")
}

func (stubs) CancelScheduledSend(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CancelScheduledSend")
}

func (stubs) CancelScheduledSendDelivery(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "CancelScheduledSendDelivery")
}

func (stubs) RetryScheduledSendDelivery(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RetryScheduledSendDelivery")
}

func (stubs) SendScheduledSendAgain(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SendScheduledSendAgain")
}

func (stubs) GetSchedulingCalendars(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.GetSchedulingCalendarsParams) {
	httperr.NotImplemented(w, r, "GetSchedulingCalendars")
}

func (stubs) CreateMeetingInvitation(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.CreateMeetingInvitationParams) {
	httperr.NotImplemented(w, r, "CreateMeetingInvitation")
}

func (stubs) GetMeetingInvitation(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetMeetingInvitation")
}

func (stubs) ChangeMeetingInvitation(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ChangeMeetingInvitation")
}

func (stubs) GetMeetingAvailability(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID, params activitiesapi.GetMeetingAvailabilityParams) {
	httperr.NotImplemented(w, r, "GetMeetingAvailability")
}

func (stubs) GetSchedulingProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetSchedulingProfile")
}

func (stubs) PutSchedulingProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PutSchedulingProfile")
}

func (stubs) PutSchedulingAlias(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PutSchedulingAlias")
}

func (stubs) MarkBookingPageShared(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "MarkBookingPageShared")
}

func (stubs) ListMeetingProposals(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.ListMeetingProposalsParams) {
	httperr.NotImplemented(w, r, "ListMeetingProposals")
}

func (stubs) CreateMeetingProposal(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.CreateMeetingProposalParams) {
	httperr.NotImplemented(w, r, "CreateMeetingProposal")
}

func (stubs) ListSchedulingTeamCandidates(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListSchedulingTeamCandidates")
}

func (stubs) ListSchedulingTeamLinks(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListSchedulingTeamLinks")
}

func (stubs) CreateSchedulingTeamLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateSchedulingTeamLink")
}

func (stubs) DeleteSchedulingTeamLink(w nethttp.ResponseWriter, r *nethttp.Request, pageId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "DeleteSchedulingTeamLink")
}

func (stubs) UpdateSchedulingTeamLink(w nethttp.ResponseWriter, r *nethttp.Request, pageId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "UpdateSchedulingTeamLink")
}

func (stubs) AnswerSchedulingTeamLink(w nethttp.ResponseWriter, r *nethttp.Request, pageId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AnswerSchedulingTeamLink")
}

func (stubs) ListSchedulingTeamRequests(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListSchedulingTeamRequests")
}

func (stubs) AnswerSchedulingTeamRequest(w nethttp.ResponseWriter, r *nethttp.Request, hostUserId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AnswerSchedulingTeamRequest")
}

func (stubs) GetHandoffAssignee(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetHandoffAssignee")
}

func (stubs) ReassignHandoff(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReassignHandoff")
}

func (stubs) Search(w nethttp.ResponseWriter, r *nethttp.Request, params searchapi.SearchParams) {
	httperr.NotImplemented(w, r, "Search")
}

func (stubs) AskSearchData(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AskSearchData")
}

func (stubs) ListSharedMailboxes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListSharedMailboxes")
}

func (stubs) ConnectSharedMailbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ConnectSharedMailbox")
}

func (stubs) ListReplyableSharedMailboxes(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListReplyableSharedMailboxes")
}

func (stubs) UpdateSharedMailbox(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateSharedMailbox")
}

func (stubs) UploadSharedMailboxHistoryFile(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UploadSharedMailboxHistoryFile")
}

func (stubs) StartSharedMailboxHistoryFile(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "StartSharedMailboxHistoryFile")
}

func (stubs) DisconnectSharedMailbox(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DisconnectSharedMailbox")
}

func (stubs) StartSharedMailboxHistoryImport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "StartSharedMailboxHistoryImport")
}

func (stubs) PreviewSharedMailboxHistoryImport(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewSharedMailboxHistoryImport")
}

func (stubs) ListSignals(w nethttp.ResponseWriter, r *nethttp.Request, params signalsapi.ListSignalsParams) {
	httperr.NotImplemented(w, r, "ListSignals")
}

func (stubs) CreateSignal(w nethttp.ResponseWriter, r *nethttp.Request, params signalsapi.CreateSignalParams) {
	httperr.NotImplemented(w, r, "CreateSignal")
}

func (stubs) ArchiveSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveSignal")
}

func (stubs) GetSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetSignal")
}

func (stubs) UpdateSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params signalsapi.UpdateSignalParams) {
	httperr.NotImplemented(w, r, "UpdateSignal")
}

func (stubs) GetSignalIntroPath(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetSignalIntroPath")
}

func (stubs) ResolveSignal(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params signalsapi.ResolveSignalParams) {
	httperr.NotImplemented(w, r, "ResolveSignal")
}

func (stubs) GetSignalWarmth(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetSignalWarmth")
}

func (stubs) ListTransitionPolicies(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListTransitionPolicies")
}

func (stubs) SetTransitionPolicy(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "SetTransitionPolicy")
}

func (stubs) ResumeTransitionPolicy(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ResumeTransitionPolicy")
}

func (stubs) GetStageAutomationReport(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetStageAutomationReport")
}

func (stubs) ListStages(w nethttp.ResponseWriter, r *nethttp.Request, params pipelinesapi.ListStagesParams) {
	httperr.NotImplemented(w, r, "ListStages")
}

func (stubs) CreateStage(w nethttp.ResponseWriter, r *nethttp.Request, params pipelinesapi.CreateStageParams) {
	httperr.NotImplemented(w, r, "CreateStage")
}

func (stubs) ArchiveStage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.ArchiveStageParams) {
	httperr.NotImplemented(w, r, "ArchiveStage")
}

func (stubs) GetStage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetStage")
}

func (stubs) UpdateStage(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.UpdateStageParams) {
	httperr.NotImplemented(w, r, "UpdateStage")
}

func (stubs) ListStageExitCriteria(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.ListStageExitCriteriaParams) {
	httperr.NotImplemented(w, r, "ListStageExitCriteria")
}

func (stubs) CreateStageExitCriterion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params pipelinesapi.CreateStageExitCriterionParams) {
	httperr.NotImplemented(w, r, "CreateStageExitCriterion")
}

func (stubs) ArchiveStageExitCriterion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, criterionId openapi_types.UUID, params pipelinesapi.ArchiveStageExitCriterionParams) {
	httperr.NotImplemented(w, r, "ArchiveStageExitCriterion")
}

func (stubs) UpdateStageExitCriterion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, criterionId openapi_types.UUID, params pipelinesapi.UpdateStageExitCriterionParams) {
	httperr.NotImplemented(w, r, "UpdateStageExitCriterion")
}

func (stubs) GetStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetStatus")
}

func (stubs) HeadStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "HeadStatus")
}

func (stubs) GetTagSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetTagSuggestion")
}

func (stubs) AcceptTagSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "AcceptTagSuggestion")
}

func (stubs) DismissTagSuggestion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DismissTagSuggestion")
}

func (stubs) ListTags(w nethttp.ResponseWriter, r *nethttp.Request, params tagsapi.ListTagsParams) {
	httperr.NotImplemented(w, r, "ListTags")
}

func (stubs) CreateTag(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateTag")
}

func (stubs) ArchiveTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveTag")
}

func (stubs) GetTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetTag")
}

func (stubs) UpdateTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params tagsapi.UpdateTagParams) {
	httperr.NotImplemented(w, r, "UpdateTag")
}

func (stubs) RemoveTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RemoveTag")
}

func (stubs) ApplyTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ApplyTag")
}

func (stubs) RestoreTagApplication(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreTagApplication")
}

func (stubs) MergeTags(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "MergeTags")
}

func (stubs) RestoreTag(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RestoreTag")
}

func (stubs) CreateTask(w nethttp.ResponseWriter, r *nethttp.Request, params activitiesapi.CreateTaskParams) {
	httperr.NotImplemented(w, r, "CreateTask")
}

func (stubs) ListTaxRates(w nethttp.ResponseWriter, r *nethttp.Request, params ratesapi.ListTaxRatesParams) {
	httperr.NotImplemented(w, r, "ListTaxRates")
}

func (stubs) RecordTaxRate(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "RecordTaxRate")
}

func (stubs) ListTeams(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.ListTeamsParams) {
	httperr.NotImplemented(w, r, "ListTeams")
}

func (stubs) CreateTeam(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateTeam")
}

func (stubs) UpdateTeam(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateTeam")
}

func (stubs) RemoveTeamMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, userId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RemoveTeamMember")
}

func (stubs) AddTeamMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, userId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AddTeamMember")
}

func (stubs) ListUsers(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.ListUsersParams) {
	httperr.NotImplemented(w, r, "ListUsers")
}

func (stubs) InviteUser(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.InviteUserParams) {
	httperr.NotImplemented(w, r, "InviteUser")
}

func (stubs) PreviewAccess(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.PreviewAccessParams) {
	httperr.NotImplemented(w, r, "PreviewAccess")
}

func (stubs) ListAssignableRoles(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListAssignableRoles")
}

func (stubs) CreateFormerMember(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateFormerMember")
}

func (stubs) NameSeats(w nethttp.ResponseWriter, r *nethttp.Request, params identityapi.NameSeatsParams) {
	httperr.NotImplemented(w, r, "NameSeats")
}

func (stubs) DeclareServiceMember(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "DeclareServiceMember")
}

func (stubs) ArchiveServiceMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveServiceMember")
}

func (stubs) GetMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetMember")
}

func (stubs) UpdateMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "UpdateMember")
}

func (stubs) GetUserAccess(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetUserAccess")
}

func (stubs) GetUserAvatar(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params identityapi.GetUserAvatarParams) {
	httperr.NotImplemented(w, r, "GetUserAvatar")
}

func (stubs) DeactivateUser(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "DeactivateUser")
}

func (stubs) GetUserHandover(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetUserHandover")
}

func (stubs) HandOverUserWork(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params identityapi.HandOverUserWorkParams) {
	httperr.NotImplemented(w, r, "HandOverUserWork")
}

func (stubs) MergeMembers(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params identityapi.MergeMembersParams) {
	httperr.NotImplemented(w, r, "MergeMembers")
}

func (stubs) RequestMemberMerge(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RequestMemberMerge")
}

func (stubs) RemoveUserMfa(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RemoveUserMfa")
}

func (stubs) IssueUserPasswordLink(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "IssueUserPasswordLink")
}

func (stubs) ReactivateUser(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ReactivateUser")
}

func (stubs) RemoveMember(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RemoveMember")
}

func (stubs) ResendUserInvite(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params identityapi.ResendUserInviteParams) {
	httperr.NotImplemented(w, r, "ResendUserInvite")
}

func (stubs) PreviewMemberRetirement(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params identityapi.PreviewMemberRetirementParams) {
	httperr.NotImplemented(w, r, "PreviewMemberRetirement")
}

func (stubs) ChangeUserRole(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ChangeUserRole")
}

func (stubs) ListUserSessions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListUserSessions")
}

func (stubs) RevokeUserSession(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, sessionId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "RevokeUserSession")
}

func (stubs) ListSavedViews(w nethttp.ResponseWriter, r *nethttp.Request, params viewsapi.ListSavedViewsParams) {
	httperr.NotImplemented(w, r, "ListSavedViews")
}

func (stubs) CreateSavedView(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateSavedView")
}

func (stubs) ArchiveSavedView(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveSavedView")
}

func (stubs) GetSavedView(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetSavedView")
}

func (stubs) UpdateSavedView(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params viewsapi.UpdateSavedViewParams) {
	httperr.NotImplemented(w, r, "UpdateSavedView")
}

func (stubs) ListVoiceProfiles(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListVoiceProfiles")
}

func (stubs) CreateVoiceProfile(w nethttp.ResponseWriter, r *nethttp.Request, params voiceapi.CreateVoiceProfileParams) {
	httperr.NotImplemented(w, r, "CreateVoiceProfile")
}

func (stubs) DeleteVoiceProfile(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.DeleteVoiceProfileParams) {
	httperr.NotImplemented(w, r, "DeleteVoiceProfile")
}

func (stubs) GetVoiceProfile(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetVoiceProfile")
}

func (stubs) UpdateVoiceProfile(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.UpdateVoiceProfileParams) {
	httperr.NotImplemented(w, r, "UpdateVoiceProfile")
}

func (stubs) CreateVoiceBuild(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.CreateVoiceBuildParams) {
	httperr.NotImplemented(w, r, "CreateVoiceBuild")
}

func (stubs) GetVoiceBuild(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, buildId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "GetVoiceBuild")
}

func (stubs) ClearVoiceCorpus(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.ClearVoiceCorpusParams) {
	httperr.NotImplemented(w, r, "ClearVoiceCorpus")
}

func (stubs) ListVoiceProfileDeltas(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.ListVoiceProfileDeltasParams) {
	httperr.NotImplemented(w, r, "ListVoiceProfileDeltas")
}

func (stubs) RejectVoiceDraft(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.RejectVoiceDraftParams) {
	httperr.NotImplemented(w, r, "RejectVoiceDraft")
}

func (stubs) GetVoiceLearningSummary(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetVoiceLearningSummary")
}

func (stubs) ListVoiceCorpusSources(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ListVoiceCorpusSources")
}

func (stubs) IngestVoiceCorpusSource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.IngestVoiceCorpusSourceParams) {
	httperr.NotImplemented(w, r, "IngestVoiceCorpusSource")
}

func (stubs) PreviewVoiceCorpusSource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewVoiceCorpusSource")
}

func (stubs) LearnVoiceFromSentMail(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.LearnVoiceFromSentMailParams) {
	httperr.NotImplemented(w, r, "LearnVoiceFromSentMail")
}

func (stubs) DeleteVoiceCorpusSource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, sourceId openapi_types.UUID, params voiceapi.DeleteVoiceCorpusSourceParams) {
	httperr.NotImplemented(w, r, "DeleteVoiceCorpusSource")
}

func (stubs) UpdateVoiceCorpusSource(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, sourceId openapi_types.UUID, params voiceapi.UpdateVoiceCorpusSourceParams) {
	httperr.NotImplemented(w, r, "UpdateVoiceCorpusSource")
}

func (stubs) ListVoiceProfileVersions(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params voiceapi.ListVoiceProfileVersionsParams) {
	httperr.NotImplemented(w, r, "ListVoiceProfileVersions")
}

func (stubs) ApplyVoiceProfileVersion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, params voiceapi.ApplyVoiceProfileVersionParams) {
	httperr.NotImplemented(w, r, "ApplyVoiceProfileVersion")
}

func (stubs) RejectVoiceProfileVersion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, params voiceapi.RejectVoiceProfileVersionParams) {
	httperr.NotImplemented(w, r, "RejectVoiceProfileVersion")
}

func (stubs) RollbackVoiceProfileVersion(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, params voiceapi.RollbackVoiceProfileVersionParams) {
	httperr.NotImplemented(w, r, "RollbackVoiceProfileVersion")
}

func (stubs) ListWebForms(w nethttp.ResponseWriter, r *nethttp.Request, params webformsapi.ListWebFormsParams) {
	httperr.NotImplemented(w, r, "ListWebForms")
}

func (stubs) CreateWebForm(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateWebForm")
}

func (stubs) ArchiveWebForm(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveWebForm")
}

func (stubs) GetWebForm(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetWebForm")
}

func (stubs) UpdateWebForm(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params webformsapi.UpdateWebFormParams) {
	httperr.NotImplemented(w, r, "UpdateWebForm")
}

func (stubs) SaveWebFormHandling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params webformsapi.SaveWebFormHandlingParams) {
	httperr.NotImplemented(w, r, "SaveWebFormHandling")
}

func (stubs) HandleExistingWebFormInquiries(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "HandleExistingWebFormInquiries")
}

func (stubs) PreviewWebFormHandling(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "PreviewWebFormHandling")
}

func (stubs) RotateWebFormSecret(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RotateWebFormSecret")
}

func (stubs) ListWebhookSubscriptions(w nethttp.ResponseWriter, r *nethttp.Request, params webhooksapi.ListWebhookSubscriptionsParams) {
	httperr.NotImplemented(w, r, "ListWebhookSubscriptions")
}

func (stubs) CreateWebhookSubscription(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "CreateWebhookSubscription")
}

func (stubs) PreviewWebhookBody(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PreviewWebhookBody")
}

func (stubs) ArchiveWebhookSubscription(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "ArchiveWebhookSubscription")
}

func (stubs) GetWebhookSubscription(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "GetWebhookSubscription")
}

func (stubs) UpdateWebhookSubscription(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params webhooksapi.UpdateWebhookSubscriptionParams) {
	httperr.NotImplemented(w, r, "UpdateWebhookSubscription")
}

func (stubs) ListWebhookDeliveries(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, params webhooksapi.ListWebhookDeliveriesParams) {
	httperr.NotImplemented(w, r, "ListWebhookDeliveries")
}

func (stubs) ReplayWebhookDelivery(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id, deliveryId openapi_types.UUID) {
	httperr.NotImplemented(w, r, "ReplayWebhookDelivery")
}

func (stubs) RotateWebhookSecret(w nethttp.ResponseWriter, r *nethttp.Request, id commonapi.Id) {
	httperr.NotImplemented(w, r, "RotateWebhookSecret")
}

func (stubs) AddWeeklyPlanCommitment(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "AddWeeklyPlanCommitment")
}

func (stubs) EditWeeklyPlanCommitment(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "EditWeeklyPlanCommitment")
}

func (stubs) AskForWeeklyPlanHelp(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AskForWeeklyPlanHelp")
}

func (stubs) AnswerWeeklyPlanCommitment(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "AnswerWeeklyPlanCommitment")
}

func (stubs) SetWeeklyPlanCommitmentState(w nethttp.ResponseWriter, r *nethttp.Request, id openapi_types.UUID) {
	httperr.NotImplemented(w, r, "SetWeeklyPlanCommitmentState")
}

func (stubs) GetCurrentWeeklyPlan(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetCurrentWeeklyPlanParams) {
	httperr.NotImplemented(w, r, "GetCurrentWeeklyPlan")
}

func (stubs) StartWeeklyPlan(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "StartWeeklyPlan")
}

func (stubs) SetWeeklyPlanContract(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "SetWeeklyPlanContract")
}

func (stubs) GetTeammateWeeklyPlan(w nethttp.ResponseWriter, r *nethttp.Request, ownerId openapi_types.UUID, params briefapi.GetTeammateWeeklyPlanParams) {
	httperr.NotImplemented(w, r, "GetTeammateWeeklyPlan")
}

func (stubs) ListWeeklyReviews(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ListWeeklyReviews")
}

func (stubs) GetLatestWeeklyReview(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetLatestWeeklyReviewParams) {
	httperr.NotImplemented(w, r, "GetLatestWeeklyReview")
}

func (stubs) GetTeamWeeklyReview(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetTeamWeeklyReviewParams) {
	httperr.NotImplemented(w, r, "GetTeamWeeklyReview")
}

func (stubs) GetActingIdentity(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetActingIdentity")
}

func (stubs) GetWorklist(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetWorklistParams) {
	httperr.NotImplemented(w, r, "GetWorklist")
}

func (stubs) MarkWorklistRowsDone(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "MarkWorklistRowsDone")
}

func (stubs) ReopenWorklistRows(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "ReopenWorklistRows")
}

func (stubs) GetTeamExceptions(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetTeamExceptions")
}

func (stubs) GetHandledForYou(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetHandledForYouParams) {
	httperr.NotImplemented(w, r, "GetHandledForYou")
}

func (stubs) GetHiddenBacklog(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "GetHiddenBacklog")
}

func (stubs) GetHiddenBacklogRows(w nethttp.ResponseWriter, r *nethttp.Request, rule briefapi.GetHiddenBacklogRowsParamsRule) {
	httperr.NotImplemented(w, r, "GetHiddenBacklogRows")
}

func (stubs) UnpinWorklistRow(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.UnpinWorklistRowParams) {
	httperr.NotImplemented(w, r, "UnpinWorklistRow")
}

func (stubs) PinWorklistRow(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "PinWorklistRow")
}

func (stubs) ConfirmMeetingReady(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.ConfirmMeetingReadyParams) {
	httperr.NotImplemented(w, r, "ConfirmMeetingReady")
}

func (stubs) UndoMeetingReady(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.UndoMeetingReadyParams) {
	httperr.NotImplemented(w, r, "UndoMeetingReady")
}

func (stubs) GetResponseMetrics(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetResponseMetricsParams) {
	httperr.NotImplemented(w, r, "GetResponseMetrics")
}

func (stubs) GetTeamBoard(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetTeamBoardParams) {
	httperr.NotImplemented(w, r, "GetTeamBoard")
}

func (stubs) GetTeamMarginceChanges(w nethttp.ResponseWriter, r *nethttp.Request, params briefapi.GetTeamMarginceChangesParams) {
	httperr.NotImplemented(w, r, "GetTeamMarginceChanges")
}

func (stubs) QueryWorkspace(w nethttp.ResponseWriter, r *nethttp.Request) {
	httperr.NotImplemented(w, r, "QueryWorkspace")
}

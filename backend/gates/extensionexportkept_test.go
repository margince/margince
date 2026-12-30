// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import "github.com/margince/margince/backend/internal/shared/gatekit"

// exportCensusFloor is the fewest exported names the census read when it was
// written; fewer means the walk or the surface changed shape.
const exportCensusFloor = 633

// publishedInV1 is the reason for a name released in v1.0.0. Every part of the
// extension API that shipped there stays, whether or not this tree calls it.
const publishedInV1 = "released in v1.0.0, so code outside this tree may call it"

// memberChatIngest is the reason for the member-owned chat ingest. A unit that
// files a member's own chats calls it. No unit in this tree does yet.
const memberChatIngest = "the member-owned chat ingest; no unit in this tree files a member's own chats yet"

// seatBoundRead is a read that runs as the unit's service member. It replaces
// a deprecated form that answers as the system actor, for units outside this
// tree that still call the old one.
const seatBoundRead = "the seat-bound form of a deprecated system read; no unit in this tree makes that read"

// testKit is the reason for extensiontest, a unit test kit. Its callers are units' tests,
// which this census does not read; extensions/finance-demo's test calls each.
const testKit = "the unit test kit; its callers are units' test files, which the census does not read"

// testKitUse is the reason for exttest, a unit test kit. A unit calls it from its own
// tests, and this census reads no test file.
const testKitUse = "the unit test kit; units call it from their tests, which this census does not read"

// knowledgeFiling is the reason for the knowledge filing. A unit that syncs an
// outside document source files into its own corpus. No unit in this tree does yet.
const knowledgeFiling = "the managed-corpus filing; no unit in this tree files outside documents yet"

// companyReaction is the reason for the doors a unit uses to react to a new
// company. No unit in this tree subscribes to company.created yet.
const companyReaction = "the company reaction doors; no unit in this tree reacts to a new company yet"

// chatThreadDoor is the reason for the chat thread door. A unit that binds a
// Teams channel's threads to records calls it. No unit in this tree does yet.
const chatThreadDoor = "the chat thread read door; no unit in this tree lists a channel's threads yet"

// homeDeclaring is the reason for the Home names. A unit that tailors Home
// names a section or an action. No unit in this tree tailors Home yet.
const homeDeclaring = "a name a unit uses to tailor Home; no unit in this tree tailors Home yet"

// exportWaivers are the exported pkg/extension names with no caller in this
// tree, each with why it stays.
var exportWaivers = gatekit.Waive(map[string]string{
	"extension/extensiontest.Check":                  testKit,
	"extension/extensiontest.CheckLink":              testKit,
	"extension/extensiontest.CheckSignal":            testKit,
	"extension.Knowledge.UpsertDocument":             knowledgeFiling,
	"extension.KnowledgeCreated":                     knowledgeFiling,
	"extension.KnowledgeReplaced":                    knowledgeFiling,
	"extension.KnowledgeUnchanged":                   knowledgeFiling,
	"extension.Runtime.Knowledge":                    knowledgeFiling,
	"extension/exttest.Runtime.Knowledge":            knowledgeFiling,
	"extension.OccurredPrecision":                    memberChatIngest,
	"extension.PostureClassified":                    memberChatIngest,
	"extension.PostureHeld":                          memberChatIngest,
	"extension.PrecisionDay":                         memberChatIngest,
	"extension.Runtime.IngestMemberBatch":            memberChatIngest,
	"extension.Runtime.MemberIngestPosition":         memberChatIngest,
	"extension.SubjectKind":                          memberChatIngest,
	"extension/crm.CreateActivityRequest.LinkTo":     publishedInV1,
	"extension/crm.Complete":                         releasedEnum,
	"extension/crm.DealRoomEngagement":               releasedEnum,
	"extension/crm.Decide":                           releasedEnum,
	"extension/crm.Derived":                          releasedEnum,
	"extension/crm.Do":                               releasedEnum,
	"extension/crm.Forwarded":                        releasedEnum,
	"extension/crm.Inbound":                          releasedEnum,
	"extension/crm.Meet":                             releasedEnum,
	"extension/crm.Moderate":                         releasedEnum,
	"extension/crm.None":                             releasedEnum,
	"extension/crm.Partial":                          releasedEnum,
	"extension/crm.ReachOut":                         releasedEnum,
	"extension/crm.Reply":                            releasedEnum,
	"extension/crm.Review":                           releasedEnum,
	"extension/crm.Social":                           releasedEnum,
	"extension/crm.Strong":                           releasedEnum,
	"extension/crm.Unassessed":                       releasedEnum,
	"extension/crm.Unreadable":                       releasedEnum,
	"extension/crm.Unverifiable":                     releasedEnum,
	"extension/crm.Weak":                             releasedEnum,
	"extension/crm.Web":                              releasedEnum,
	"extension/crm.Active":                           publishedInV1,
	"extension/crm.Candidate":                        publishedInV1,
	"extension/crm.Dormant":                          publishedInV1,
	"extension/crm.Ended":                            publishedInV1,
	"extension/crm.Ready":                            publishedInV1,
	"extension/crm.Signed":                           publishedInV1,
	"extension.APIBasePath":                          publishedInV1,
	"extension.Activities.Mail":                      publishedInV1,
	"extension.ActivityRepo.Create":                  publishedInV1,
	"extension.AuditErase":                           publishedInV1,
	"extension.AuditRestore":                         publishedInV1,
	"extension.Authority.CanRead":                    publishedInV1,
	"extension.Authority.CanWrite":                   publishedInV1,
	"extension.CallerSystem":                         publishedInV1,
	"extension.CallerType":                           publishedInV1,
	"extension.CompanyRepo.SetExtensionTypes":        publishedInV1,
	"extension.Core.Members":                         companyReaction,
	"extension/exttest.Core.Members":                 companyReaction,
	"extension.ConnectionLiveChecker":                publishedInV1,
	"extension.Core.LinkSuggestions":                 publishedInV1,
	"extension.Core.ChatThreads":                     chatThreadDoor,
	"extension/exttest.Core.ChatThreads":             testKitUse,
	"extension.Core.Notices":                         publishedInV1,
	"extension.Core.Signals":                         publishedInV1,
	"extension.DeleteErasable":                       publishedInV1,
	"extension.DirectionOutbound":                    publishedInV1,
	"extension.Disposition":                          publishedInV1,
	"extension.EntryIcons":                           publishedInV1,
	"extension.EventHandler":                         publishedInV1,
	"extension.FinanceInvoiceDocument":               publishedInV1,
	"extension.IconCamera":                           publishedInV1,
	"extension.IconCheckSquare":                      publishedInV1,
	"extension.IconClipboardList":                    publishedInV1,
	"extension.IconFileText":                         publishedInV1,
	"extension.IconMapPin":                           publishedInV1,
	"extension.IconMessageSquare":                    publishedInV1,
	"extension.InboundHandler":                       publishedInV1,
	"extension.InboundRequest.SignedPayload":         publishedInV1,
	"extension.LinkSuggestionCreated":                publishedInV1,
	"extension.LinkSuggestionExcluded":               publishedInV1,
	"extension.LinkSuggestionExisting":               publishedInV1,
	"extension.LinkSuggestionRepo.Propose":           publishedInV1,
	"extension.MaxAddressLength":                     publishedInV1,
	"extension.MaxAddresses":                         publishedInV1,
	"extension.MaxBatchRecords":                      publishedInV1,
	"extension.MaxBodyRunes":                         publishedInV1,
	"extension.MaxChannelUserIDLength":               publishedInV1,
	"extension.MaxDisplayNameRunes":                  publishedInV1,
	"extension.MaxEventPayloadBytes":                 publishedInV1,
	"extension.MaxInboundBody":                       publishedInV1,
	"extension.MaxInboundNonce":                      publishedInV1,
	"extension.MaxInboundRef":                        publishedInV1,
	"extension.MaxInboundSkew":                       publishedInV1,
	"extension.MaxLandedCustomFields":                publishedInV1,
	"extension.MaxParticipants":                      publishedInV1,
	"extension.MaxPositionBytes":                     publishedInV1,
	"extension.MaxRawBytes":                          publishedInV1,
	"extension.MaxRelinkActivities":                  publishedInV1,
	"extension.MaxSubjectRunes":                      publishedInV1,
	"extension.MaxThreadKeyLength":                   publishedInV1,
	"extension.MessageSender":                        publishedInV1,
	"extension.NewRequest":                           publishedInV1,
	"extension.OAuthGrantFunc":                       publishedInV1,
	"extension.OutboundClient":                       publishedInV1,
	"extension.ParseRecordKindName":                  publishedInV1,
	"extension.ParticipantRoleCC":                    publishedInV1,
	"extension.ParticipantRoleOrganizer":             publishedInV1,
	"extension.ParticipantRoleTo":                    publishedInV1,
	"extension.ParticipantRoles":                     publishedInV1,
	"extension.RbacDefaultsEqual":                    publishedInV1,
	"extension.ReadPage":                             publishedInV1,
	"extension.RecordRef":                            publishedInV1,
	"extension.RecordRefusedError":                   publishedInV1,
	"extension.RefusalAddresses":                     publishedInV1,
	"extension.RefusalCounterparty":                  publishedInV1,
	"extension.RefusalParticipants":                  publishedInV1,
	"extension.RefusalSize":                          publishedInV1,
	"extension.RefuseNonPublic":                      publishedInV1,
	"extension.ReportNamePrefix":                     publishedInV1,
	"extension.ReservedNets":                         publishedInV1,
	"extension.Runtime.Authority":                    publishedInV1,
	"extension.Runtime.Directory":                    publishedInV1,
	"extension.Runtime.IngestBatch":                  publishedInV1,
	"extension.Runtime.IngestPosition":               publishedInV1,
	"extension.Runtime.OAuthAccessToken":             publishedInV1,
	"extension.Runtime.OAuthDisconnect":              publishedInV1,
	"extension.Runtime.SetAside":                     publishedInV1,
	"extension.Runtime.SyncNow":                      publishedInV1,
	"extension.SetAsideKind":                         publishedInV1,
	"extension.SettingSwitch":                        publishedInV1,
	"extension.SettingText":                          publishedInV1,
	"extension.SignalFieldBool":                      publishedInV1,
	"extension.SignalFieldType":                      publishedInV1,
	"extension.SignalFields":                         publishedInV1,
	"extension.SignalRepo.Create":                    publishedInV1,
	"extension.SignalTypeDeclaration.PersonalFields": publishedInV1,
	"extension.SigningScope":                         publishedInV1,
	"extension.SlotCompanyHeader":                    publishedInV1,
	"extension.SlotCompanyMark":                      publishedInV1,
	"extension.SlotCompanyPanel":                     publishedInV1,
	"extension.SlotContactMark":                      publishedInV1,
	"extension.SlotContactPanel":                     publishedInV1,
	"extension.SlotDealHeader":                       publishedInV1,
	"extension.SlotDealMark":                         publishedInV1,
	"extension.SlotDealPanel":                        publishedInV1,
	"extension.SystemRoleKeys":                       publishedInV1,
	"extension.Tombstone":                            publishedInV1,
	"extension.Tx.Core":                              publishedInV1,
	"extension.ValidatePopulation":                   publishedInV1,
	"extension/jurisdiction.Period.Cutoff":           publishedInV1,
	"extension/messaging.PurposeClasses":             publishedInV1,
	"extension/reach.Lead":                           publishedInV1,
	"extension/reach.Value":                          publishedInV1,
	"extension.Activities.OpenAttachment":            "the door a unit reads a workspace mail's file through; no unit in this tree reads one",
	"extension.HomeReporter":                         "the job runtime exposes this optional capability to extensions such as the greeting fixture",
	"extension.HomeReporter.ReportHome":              "an extension reports business counts through the running job. The greeting fixture records its completed note",
	"extension.HomeReviewer.Review":                  "a provider can declare review support without running a model when the directory is read",
	"extension.HomeSectionMeetings":                  homeDeclaring,
	"extension.HomeSectionWin":                       homeDeclaring,
	"extension.HomeSectionWorkQueue":                 homeDeclaring,
	"extension.HomeSectionOtherWork":                 homeDeclaring,
	"extension.AppGroupIntelligence":                 "an app group a unit may place its app in; the units in this tree use another",
	"extension.AppGroupRecords":                      "an app group a unit may place its app in; the units in this tree use another",
	"extension.CompanyTypeNamePattern":               "the source gates/extensionnamegrammar_test.go holds every company-type copy to",
	"extension.QualifiedNamePattern":                 "the source gates/extensionnamegrammar_test.go holds every `ext:` kind copy to",
	"extension.Authority.CanReadAs":                  seatBoundRead,
	"extension.Authority.CanWriteAs":                 seatBoundRead,
	"extension.Deals.GetAs":                          seatBoundRead,
	"extension.Deals.ResponsibleAs":                  seatBoundRead,
	"extension.Directory.EmailsAs":                   seatBoundRead,
	"extension.Directory.ByRole":                     "the door a unit finds members by role through; no unit in this tree asks",
	"extension.MailContentState":                     "the state a unit reads off MailContent; no unit in this tree reads mail content",
	"extension.MailDealHook":                         "the hook type a unit declares to adjust a mail's deal; no unit in this tree declares one",
	"extension.MailPartiesHook":                      "the hook type a unit declares to adjust a mail's parties; no unit in this tree declares one",
	"extension.MailReasonLimit":                      "the bound a unit's mail hook reason is held to; no unit in this tree declares a mail hook",
	"extension.Runtime.MailContent":                  "the door a unit reads a mail's words through; no unit in this tree reads one",
	"extension/reach.Deal":                           "a unit declares a column holding deal ids so a deal merge moves it; no unit in this tree has one",
	"extension/messaging.Rules.ResolveCitation":      "a rule pack outside this tree fills a citation through it; Rules.Validate calls it inside the package",
	"extension/exttest.Core":                         testKitUse,
	"extension/exttest.Core.LinkSuggestions":         testKitUse,
	"extension/exttest.Core.Notices":                 testKitUse,
	"extension/exttest.Core.Signals":                 testKitUse,
	"extension/exttest.Runtime":                      testKitUse,
	"extension/exttest.Runtime.Authority":            testKitUse,
	"extension/exttest.Runtime.Directory":            testKitUse,
	"extension/exttest.Runtime.IngestBatch":          testKitUse,
	"extension/exttest.Runtime.IngestMemberBatch":    testKitUse,
	"extension/exttest.Runtime.IngestPosition":       testKitUse,
	"extension/exttest.Runtime.MailContent":          testKitUse,
	"extension/exttest.Runtime.MemberIngestPosition": testKitUse,
	"extension/exttest.Runtime.OAuthAccessToken":     testKitUse,
	"extension/exttest.Runtime.OAuthDisconnect":      testKitUse,
	"extension/exttest.Runtime.SetAside":             testKitUse,
	"extension/exttest.Runtime.SyncNow":              testKitUse,
	"extension/exttest.Secrets":                      testKitUse,
})

const releasedEnum = "external extensions can still use the enum names published before the generator added a type prefix"

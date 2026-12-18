var MarginceDS = (() => {
  var __create = Object.create;
  var __defProp = Object.defineProperty;
  var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
  var __getOwnPropNames = Object.getOwnPropertyNames;
  var __getProtoOf = Object.getPrototypeOf;
  var __hasOwnProp = Object.prototype.hasOwnProperty;
  var __esm = (fn, res, err) => function __init() {
    if (err) throw err[0];
    try {
      return fn && (res = (0, fn[__getOwnPropNames(fn)[0]])(fn = 0)), res;
    } catch (e) {
      throw err = [e], e;
    }
  };
  var __commonJS = (cb, mod) => function __require() {
    try {
      return mod || (0, cb[__getOwnPropNames(cb)[0]])((mod = { exports: {} }).exports, mod), mod.exports;
    } catch (e) {
      throw mod = 0, e;
    }
  };
  var __export = (target, all) => {
    for (var name in all)
      __defProp(target, name, { get: all[name], enumerable: true });
  };
  var __copyProps = (to, from, except, desc) => {
    if (from && typeof from === "object" || typeof from === "function") {
      for (let key of __getOwnPropNames(from))
        if (!__hasOwnProp.call(to, key) && key !== except)
          __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
    }
    return to;
  };
  var __toESM = (mod, isNodeMode, target) => (target = mod != null ? __create(__getProtoOf(mod)) : {}, __copyProps(
    // If the importer is in node compatibility mode or this is not an ESM
    // file that has been converted to a CommonJS file using a Babel-
    // compatible transform (i.e. "__esModule" has not been set), then set
    // "default" to the CommonJS "module.exports" for node compatibility.
    isNodeMode || !mod || !mod.__esModule ? __defProp(target, "default", { value: mod, enumerable: true }) : target,
    mod
  ));
  var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);

  // <define:import.meta.env>
  var init_define_import_meta_env = __esm({
    "<define:import.meta.env>"() {
    }
  });

  // shim:react-shim
  var require_react_shim = __commonJS({
    "shim:react-shim"(exports, module) {
      init_define_import_meta_env();
      var R = window.React;
      function np(p, k) {
        var o = {};
        for (var x in p) if (x !== "children") o[x] = p[x];
        if (k !== void 0) o.key = k;
        return o;
      }
      function jsx(t, p, k) {
        var c = p && p.children;
        return c === void 0 ? R.createElement(t, np(p, k)) : R.createElement(t, np(p, k), c);
      }
      function jsxs(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx;
      module.exports.jsxs = jsxs;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs : jsx)(t, p, k);
      };
      module.exports.Fragment = R.Fragment;
    }
  });

  // shim:react-dom-shim
  var require_react_dom_shim = __commonJS({
    "shim:react-dom-shim"(exports, module) {
      init_define_import_meta_env();
      var D = window.ReactDOM;
      var n = function() {
      };
      module.exports = Object.assign({ preload: n, preinit: n, preconnect: n, prefetchDNS: n, preloadModule: n, preinitModule: n }, D);
    }
  });

  // frontend/.design-sync-entry.ts
  var design_sync_entry_exports = {};
  __export(design_sync_entry_exports, {
    ApprovalGate: () => ApprovalGate,
    AttainmentRing: () => AttainmentRing,
    AutonomyDot: () => AutonomyDot,
    Avatar: () => Avatar,
    AvatarStack: () => AvatarStack,
    Badge: () => Badge,
    Button: () => Button,
    Card: () => Card,
    Checkbox: () => Checkbox,
    Chip: () => Chip,
    ConfidenceMeter: () => ConfidenceMeter,
    ConfirmModal: () => ConfirmModal,
    CoreFeed: () => CoreFeed,
    CoreLiquid: () => CoreLiquid,
    CountLine: () => CountLine,
    DataTable: () => DataTable,
    DealCard: () => DealCard,
    Disclosure: () => Disclosure,
    EmptyState: () => EmptyState,
    EvidenceChip: () => EvidenceChip,
    EvidenceMark: () => EvidenceMark,
    ExplainNumber: () => ExplainNumber,
    Field: () => Field,
    FieldDiff: () => FieldDiff,
    FieldGrid: () => FieldGrid,
    FieldGuard: () => FieldGuard,
    FieldRow: () => FieldRow,
    GroupedTimelineList: () => GroupedTimelineList,
    INTRO_MS: () => INTRO_MS,
    InlineChoice: () => InlineChoice,
    InlineText: () => InlineText,
    Kbd: () => Kbd,
    ListSurface: () => ListSurface,
    ListTable: () => ListTable,
    LocaleProvider: () => LocaleProvider,
    Logomark: () => Logomark,
    MarginceCoreScene: () => MarginceCoreScene,
    MarginceWorkbench: () => MarginceWorkbench,
    Menu: () => Menu,
    Meter: () => Meter,
    Modal: () => Modal,
    MoneyInput: () => MoneyInput,
    MorningBriefItem: () => MorningBriefItem,
    OverflowMenu: () => OverflowMenu,
    Panel: () => Panel,
    PanelBody: () => PanelBody,
    PanelRow: () => PanelRow,
    PassportChip: () => PassportChip,
    PassportSelect: () => PassportSelect,
    PipelineBoard: () => PipelineBoard,
    ProvenanceTag: () => ProvenanceTag,
    ProviderMark: () => ProviderMark,
    Radio: () => Radio,
    RecordPicker: () => RecordPicker,
    RecordView: () => RecordView,
    RoleBadge: () => RoleBadge,
    ScopeChips: () => ScopeChips,
    SearchField: () => SearchField,
    SectionHeader: () => SectionHeader,
    SegmentedControl: () => SegmentedControl,
    Select: () => Select,
    Skeleton: () => Skeleton,
    Sparkline: () => Sparkline,
    StagedProposal: () => StagedProposal,
    StagingCard: () => StagingCard,
    StatCard: () => StatCard,
    TextInput: () => TextInput,
    Textarea: () => Textarea,
    TimelineRow: () => TimelineRow,
    WINDOW_BLURRED_ATTRIBUTE: () => WINDOW_BLURRED_ATTRIBUTE,
    coreBufferSize: () => coreBufferSize,
    isWindowFocused: () => isWindowFocused,
    providerBrandName: () => providerBrandName,
    retainWindowFocusSignal: () => retainWindowFocusSignal,
    subscribeToWindowFocus: () => subscribeToWindowFocus,
    toEvidence: () => toEvidence,
    useCloseOnEscape: () => useCloseOnEscape,
    useCloseOnOutsideClick: () => useCloseOnOutsideClick,
    useDocumentIntro: () => useDocumentIntro,
    useLocale: () => useLocale,
    usePrefersReducedMotion: () => usePrefersReducedMotion,
    useT: () => useT,
    useTypeStream: () => useTypeStream
  });
  init_define_import_meta_env();

  // frontend/src/i18n/index.tsx
  init_define_import_meta_env();

  // frontend/src/composition/extlocales.gen.ts
  init_define_import_meta_env();
  var extensionCopy = {};

  // frontend/src/i18n/index.tsx
  var import_react = __toESM(require_react_shim(), 1);

  // frontend/src/i18n/de.ts
  init_define_import_meta_env();
  var de = {
    "app.title": "Margince Design-Tokens",
    "app.subtitle": "Ledger Green (ADR-0040) \u2014 die kanonischen Werte spiegeln die Spec-Mockups; Tests pinnen sie.",
    "theme.toDark": "Dunkles Design",
    "theme.toLight": "Helles Design",
    // Die beiden Designs als Optionen einer Auswahl: Einstellungen → Konto zeigt
    // beide gleichzeitig, also heißt jede so, wie sie IST, und nicht danach, was
    // ein Klick tut. Die beiden Labels darüber bleiben die Namen des reinen
    // Icon-Schalters auf Anmeldung und Onboarding.
    "theme.light": "Hell",
    "theme.dark": "Dunkel",
    "section.surfaces": "Fl\xE4chen",
    "section.accentAi": "Akzent & KI",
    "section.text": "Text",
    "section.status": "Status",
    "section.typeRamp": "Schriftgr\xF6\xDFen",
    "section.trust": "Vertrauens-Primitive (B-EP09.3a)",
    "type.display": "Display \u2014 Outfit 600",
    "type.body": "Flie\xDFtext \u2014 DM Sans 400, die Standard-Leseschrift.",
    "type.mono": "Mono \u2014 JetBrains Mono, Evidenz-Snippets und IDs.",
    "trust.accept": "\xDCbernehmen",
    "trust.edit": "Bearbeiten",
    "trust.dismiss": "Verwerfen",
    "trust.save": "Speichern",
    "trust.typedByYou": "von dir eingetragen",
    "trust.typedByHuman": "von einer Person eingetragen",
    "trust.typedByPrefix": "eingetragen von",
    "trust.sourceUnknown": "Herkunft nicht erfasst",
    "trust.agentTag": "Agent: {agent}",
    "trust.connectorTag": "\xFCber {connector}",
    "trust.dismissed": "Vorschlag verworfen.",
    "trust.stagedProposal": "vorgemerkter Vorschlag",
    "trust.resolvedValue": "\xFCbernommener Wert",
    "trust.editValue": "{description} bearbeiten",
    "trust.evidenceFrom": "Beleg von {source}",
    "history.created": "\u2014 angelegt \u2014",
    "history.oldValue": "Vorheriger Wert",
    "history.newValue": "Neuer Wert",
    "history.cleared": "\u2014 geleert \u2014",
    "history.passport": "Agent-Passport",
    "history.empty": "Keine \xC4nderungen erfasst",
    "history.onBehalfOf": "im Auftrag von {name}",
    "history.fieldEmpty": "Beim Anlegen gesetzt und nie ge\xE4ndert \u2014 der Audit-Log verzeichnet keine Bearbeitungen. Ein leerer Verlauf ist ehrlich, keine L\xFCcke.",
    "history.filterEmpty": "Keine \xC4nderungen entsprechen diesem Filter.",
    "history.clearFilter": "Filter zur\xFCcksetzen",
    "history.allFields": "Alle Felder",
    "history.actorAll": "Alle",
    "history.actorHuman": "Mensch",
    "history.actorAgent": "Agent",
    "history.tabChanges": "\xC4nderungen",
    "history.tabFields": "Feldverlauf",
    "confidence.high": "hoch",
    "confidence.med": "mittel",
    "confidence.low": "niedrig",
    "autonomy.auto": "automatisch",
    "autonomy.confirm": "erst best\xE4tigen",
    "nav.home": "Start",
    "nav.contacts": "Kontakte",
    "nav.companies": "Firmen",
    "nav.leads": "Leads",
    "nav.deals": "Pipeline",
    "nav.tasks": "Aufgaben",
    "nav.inbox": "Freigaben",
    "nav.reports": "Berichte",
    "nav.ai": "Margince fragen",
    "nav.settings": "Einstellungen",
    "nav.design": "Designsystem",
    "nav.automations": "Automatisierungen",
    "nav.group.records": "Datens\xE4tze",
    "nav.group.work": "Arbeit",
    "nav.group.intelligence": "Auswertung",
    "nav.dedupe": "Duplikate",
    "nav.products": "Produkte",
    "nav.offerTemplates": "Angebotsvorlagen",
    "nav.offers": "Angebot",
    "nav.share": "Freigabe",
    "nav.search": "Suchergebnisse",
    "shell.railAria": "Hauptnavigation",
    "shell.logoAria": "Margince",
    "shell.search": "Suche",
    "shell.signOutAria": "Abmelden",
    "shell.collapse": "Seitenleiste einklappen",
    "shell.expand": "Seitenleiste ausklappen",
    "shell.accountAria": "Konto",
    "shell.account": "Konto",
    "shell.theme": "Design",
    "shell.views": "Ansichten",
    "shell.more": "Mehr",
    "shell.unknownPage": "Nicht gefunden",
    "shell.closeMenu": "Schlie\xDFen",
    "shell.navBack": "Zur\xFCck",
    "shell.navBackTo": "Zur\xFCck zu {name}",
    "shell.navTop": "Bereiche",
    "shell.sectionSwitch": "{name} \u2014 Bereich wechseln",
    "agent.title": "Margince KI",
    "agent.regionAria": "Margince-KI-Status",
    "agent.configured": "Konfiguriert",
    "agent.exampleActivity": "4 neue Kontakte werden angereichert",
    "agent.exampleRouting": "Lokal + Cloud",
    "agent.exampleCost": "\u20AC2,41",
    "agent.fixture": "Beispieldaten",
    "agent.approvals": "Freigaben offen",
    "agent.toolsTitle": "Agent-Werkzeuge",
    "agent.toolsSummary": "{auto} automatisch \xB7 {confirm} best\xE4tigen",
    "agent.activityLabel": "Aktivit\xE4t",
    "agent.routingLabel": "Routing",
    "agent.spendLabel": "Ausgaben heute",
    "locale.name.en": "English",
    "locale.name.de": "Deutsch",
    "locale.name.vi": "Ti\u1EBFng Vi\u1EC7t",
    "locale.switchLabel": "Sprache",
    "screen.pending": "Noch nicht gebaut \u2014 diese Oberfl\xE4che kommt mit ihrem Build-Ticket.",
    "ext.notFound": "Auf dieser Installation ist keine Erweiterung namens \u201E{name}\u201C aktiviert.",
    "ext.operations": "Ver\xF6ffentlichte Operationen",
    "search.title": "Suche",
    "search.placeholder": "Personen, Firmen, Deals, Aktivit\xE4ten, Leads durchsuchen\u2026",
    "search.empty": "Keine Treffer f\xFCr \u201E{q}\u201C.",
    "search.group.person": "Personen",
    "search.group.organization": "Organisationen",
    "search.group.deal": "Deals",
    "search.group.activity": "Aktivit\xE4ten",
    "search.group.lead": "Leads",
    "search.why": "Warum dieses Ergebnis",
    "search.relevance": "Relevanz {pct}%",
    "search.tier.authoritative": "verifiziert",
    "search.tier.mirrored": "aus HubSpot",
    "context.title": "Verwandte Belege",
    "context.empty": "Noch nichts Verwandtes.",
    "palette.aria": "Befehlspalette",
    "palette.placeholder": "Wohin? Oder frag einfach etwas\u2026",
    "palette.empty": "Keine Treffer.",
    "palette.askAi": "KI fragen: \u201E{query}\u201C",
    "palette.typeScreen": "Ansicht",
    "palette.typeAction": "Aktion",
    "palette.typeRecord": "Datensatz",
    "palette.seeAll": "Alle Ergebnisse f\xFCr \u201E{query}\u201C anzeigen",
    "action.newDeal": "Neuer Deal",
    "action.readCompany": "Firma einlesen",
    "action.booking": "Buchungsseite",
    "fab.open": "Dazu fragen",
    "fab.close": "Schlie\xDFen",
    "fab.panelAria": "Zu diesem Datensatz fragen",
    "fab.context": "Frage zu {context}",
    "fab.scope": "Dein Agent liest nur, was du sehen kannst.",
    "fab.inputAria": "Deine Frage",
    "fab.placeholder": "Frag zu dem, was du gerade offen hast\u2026",
    "fab.send": "Fragen",
    "explain.open": "Diese Zahl erkl\xE4ren",
    "explain.title": "So setzt sich die Zahl zusammen",
    "explain.rate": "Kurs {rate} am {date}",
    "brief.nothingSent": "Noch nichts versendet",
    "board.count": "{count} Deals",
    "board.weighted": "gewichtet {value}",
    "deal.stalled": "stockt",
    "deal.archived": "archiviert",
    "deal.singleThreaded": "nur ein Kontakt",
    "deal.staged": "vorgemerkt",
    "record.timeline": "Verlauf",
    "record.edit": "Bearbeiten",
    "record.save": "Speichern",
    "record.archive": "Archivieren",
    "record.disqualify": "Disqualifizieren",
    "record.archiveConfirm": "Bist du sicher? Das archiviert den Datensatz \u2014 es gibt keine R\xFCckg\xE4ngig-Funktion.",
    "record.disqualifyConfirm": "Bist du sicher? Das disqualifiziert und archiviert den Lead \u2014 es gibt keine R\xFCckg\xE4ngig-Funktion.",
    "record.archived": "Archiviert",
    "record.archivedReadOnly": "Diese Firma ist archiviert. Stellen Sie sie wieder her, um etwas zu \xE4ndern.",
    "record.share": "Teilen",
    "record.moreActions": "Weitere Aktionen",
    "record.fullHistory": "Vollst\xE4ndiger Verlauf",
    "share.title": "Diesen Datensatz teilen",
    "share.ceiling.pre": "Eine Freigabe \xE4ndert, wer ",
    "share.ceiling.recordEmphasis": "genau diesen einen Datensatz",
    "share.ceiling.mid": " sehen kann \u2014 sonst nichts am Zugriffsbereich einer Person. Eine Freigabe ist auf deinen eigenen Zugriff begrenzt, ",
    "share.ceiling.noWider": "nicht weiter",
    "share.ceiling.post": ".",
    "share.unknownRecord": "Dieser Datensatztyp kann nicht geteilt werden.",
    "share.grantAccess": "Zugriff gew\xE4hren",
    "share.subject": "Person oder Team",
    "share.alreadyGranted": "hat bereits eine Freigabe",
    "share.kindPerson": "Person",
    "share.kindTeam": "Team",
    "share.access": "Zugriffsstufe",
    "share.access.read": "Lesen",
    "share.access.write": "Schreiben",
    "share.access.readNote": "Kann diesen Datensatz \xF6ffnen und lesen \u2014 nicht bearbeiten oder senden.",
    "share.access.writeNote": "Kann diesen Datensatz \xF6ffnen, bearbeiten und erg\xE4nzen \u2014 nicht Eigent\xFCmerschaft oder Freigaben \xE4ndern.",
    "share.expiry": "Ablauf",
    "share.expiry.none": "Kein Ablauf (bis zum Widerruf)",
    "share.expiry.day": "L\xE4uft in 24 Stunden ab",
    "share.expiry.week": "L\xE4uft in 7 Tagen ab",
    "share.expiry.month": "L\xE4uft in 30 Tagen ab",
    "share.reason": "Grund",
    "share.grant": "Zugriff gew\xE4hren",
    "share.whoHasAccess": "Wer hat Zugriff",
    "share.grantedBy": "gew\xE4hrt von",
    "share.revoke": "Widerrufen",
    "share.revokeConfirm": "Diese Freigabe widerrufen? Der Zugriff auf diesen Datensatz entf\xE4llt beim n\xE4chsten Request \u2014 es gibt keine R\xFCckg\xE4ngig-Funktion.",
    "share.approvalRequired": "Diese Freigabe braucht erst eine Genehmigung \u2014 sie wurde in den Genehmigungs-Posteingang eingereiht, aber noch nicht angewendet.",
    "share.empty": "Noch keine manuellen Freigaben f\xFCr diesen Datensatz.",
    "share.teamMembers.one": "Team \xB7 {count} Mitglied",
    "share.teamMembers.other": "Team \xB7 {count} Mitglieder",
    "share.rosterLoading": "Personen und Teams werden geladen\u2026",
    "share.rosterErrorUsers": "Personenliste konnte nicht geladen werden \u2014 Teams werden unten angezeigt.",
    "share.rosterErrorTeams": "Teamliste konnte nicht geladen werden \u2014 Personen werden unten angezeigt.",
    "share.rosterErrorBoth": "Personen und Teams konnten nicht geladen werden.",
    "share.rosterEmpty": "Keine freigebbaren Personen oder Teams gefunden.",
    "edit.versionSkew": "Dieser Datensatz hat sich ge\xE4ndert, seit du ihn ge\xF6ffnet hast \u2014 neu laden und erneut versuchen.",
    "merge.person": "Kontakt zusammenf\xFChren",
    "merge.org": "Firma zusammenf\xFChren",
    "merge.searchPlaceholder": "Suchen\u2026",
    "merge.pickTarget": "\xDCberlebenden Datensatz ausw\xE4hlen",
    "merge.confirm": "{source} in {target} zusammenf\xFChren? {source} wird archiviert.",
    "merge.submit": "Zusammenf\xFChren",
    "tab.overview": "\xDCbersicht",
    "tab.relationships": "Personen & Firmen",
    "tab.partner": "Partner",
    "tab.rollup": "Roll-up",
    "tab.history": "Verlauf",
    "rollup.weightedPipeline": "Gewichtete Pipeline",
    "rollup.closedWon": "Abgeschlossen (aktuelles Quartal)",
    "rollup.activity30d": "Aktivit\xE4t (30 Tage)",
    "rollup.accounts": "Zusammengefasste Accounts",
    "rollup.excluded": "{count} f\xFCr dich nicht sichtbare Account(s) wurden ausgeschlossen",
    "rollup.fxUnavailable": "Ein Wechselkurs fehlt \u2014 das Roll-up kann nicht berechnet werden.",
    "rollup.computedAt": "Berechnet am {when}",
    "nav.partners": "Partner",
    "partner.setup": "Zum Partner machen",
    "partner.edit": "Partner bearbeiten",
    "partner.none": "Noch kein Partner",
    "partner.organization": "Organisation",
    "partner.role": "Partnerrolle",
    "partner.roleAll": "Alle Rollen",
    "partner.certStatus": "Zertifizierungsstatus",
    "partner.certStatusAll": "Alle Status",
    "partner.marginTier": "Margen-Stufe",
    "partner.stage": "Beziehungsphase",
    "partner.nextStep": "N\xE4chster Schritt",
    "partner.nextStepDue": "N\xE4chster Schritt f\xE4llig",
    "partner.servedSegments": "Betreute Segmente",
    "partner.servedSegmentsHint": "kommagetrennt",
    "partner.role.hosting": "Hosting",
    "partner.role.consulting": "Beratung",
    "partner.role.strategic": "Strategisch",
    "partner.cert.applied": "Beantragt",
    "partner.cert.certified": "Zertifiziert",
    "partner.cert.suspended": "Ausgesetzt",
    "partner.marginTier.tier1": "Stufe 1 (15 %)",
    "partner.marginTier.tier2": "Stufe 2 (20 %)",
    "partner.marginTier.tier3": "Stufe 3 (25 %)",
    "partner.stage.research": "Recherche",
    "partner.stage.identified": "Identifiziert",
    "partner.stage.contacted": "Kontaktiert",
    "partner.stage.inConversation": "Im Gespr\xE4ch",
    "partner.stage.fitConfirmed": "Passung best\xE4tigt",
    "partner.stage.agreementPending": "Vereinbarung ausstehend",
    "partner.stage.active": "Aktiv",
    "partner.stage.activeReferring": "Aktiv \u2014 empfiehlt",
    "partner.stage.dormant": "Ruhend",
    "partner.stage.noFit": "Keine Passung",
    "rel.add": "Beziehung hinzuf\xFCgen",
    "rel.kind": "Art",
    "rel.role": "Rolle",
    "rel.startedAt": "Beginn",
    "rel.endedAt": "Ende",
    "rel.current": "aktuell",
    "rel.remove": "Entfernen",
    "rel.removeConfirm": "Bist du sicher? Das entfernt die Beziehung \u2014 es gibt keine R\xFCckg\xE4ngig-Funktion.",
    "rel.empty": "Noch keine Beziehungen",
    "rel.counterparty": "Verkn\xFCpft mit",
    "rel.dates": "Zeitraum",
    "rel.pickCounterparty": "Die andere Seite ausw\xE4hlen",
    "rel.addConfirm": "{kind}-Verkn\xFCpfung zu {target} hinzuf\xFCgen.",
    "rel.kind.employment": "Anstellung",
    "rel.kind.dealStakeholder": "Deal-Beteiligter",
    "rel.kind.projectStakeholder": "Projekt-Beteiligter",
    "rel.kind.partnerOf": "Partner von",
    "rel.kind.referredBy": "Empfohlen von",
    "rel.kind.coSellWith": "Co-Sell mit",
    "common.error": "Konnten diese Ansicht nicht laden.",
    "common.errorNoCause": "Die Anfrage ist fehlgeschlagen. Keine Ursache gemeldet.",
    "common.retry": "Erneut versuchen",
    "common.empty": "Hier ist noch nichts.",
    "common.saving": "Wird gespeichert\u2026",
    // "Funktioniert nicht mehr", nicht "Fehler aufgetreten": die Ansicht ist
    // stehengeblieben, und das ist die Beobachtung, die der Lesende selbst
    // machen kann. Kein Wort über den Fehler.
    "app.errorTitle": "Diese Ansicht funktioniert nicht mehr.",
    "app.errorBody": "Versuch es noch einmal. Wenn es weiter fehlschl\xE4gt, lade die Seite neu.",
    "app.errorRetry": "Erneut versuchen",
    "list.search": "Suchen",
    "list.sort": "Sortieren",
    "list.showArchived": "Archivierte anzeigen",
    "list.loadMore": "Mehr laden",
    "list.sortNewest": "Neueste",
    "list.sortScore": "Score",
    "list.viewAll": "Alle",
    "list.viewAZ": "A\u2013Z",
    "list.viewHighestScore": "H\xF6chster Score",
    "list.viewHot": "Hei\xDF",
    "list.overlayReadOnly": "Sortierung und Filter laufen \xFCber HubSpot \u2014 dort \xF6ffnen",
    "table.range": "{first}\u2013{last} von {count} {unit}",
    "table.prev": "\u2039 Zur\xFCck",
    "table.next": "Weiter \u203A",
    "table.rowsPerPage": "Zeilen pro Seite",
    "table.perPage": "{count} pro Seite",
    "table.sortedBy": "sortiert nach {column}",
    "table.columns": "Spalten",
    "table.shownColumns": "Sichtbare Spalten",
    "table.compact": "Kompakt",
    "table.sortBy": "Nach {column} sortieren",
    "table.clearFilter": "Filter {filter} zur\xFCcksetzen",
    "table.noMatches": "Keine {unit} passen zu diesen Filtern.",
    "table.clearFilters": "Filter zur\xFCcksetzen",
    "table.none": "Noch keine {unit}.",
    "table.actions": "Aktionen",
    "table.rangeLoaded": "{first}\u2013{last} von bisher {count} geladenen {unit}",
    "unit.contacts": "Kontakte",
    "unit.companies": "Firmen",
    "unit.leads": "Leads",
    "unit.partners": "Partner",
    "unit.products": "Produkte",
    "unit.offerTemplates": "Angebotsvorlagen",
    "table.filter": "Filter",
    "table.filterSearch": "Attribute durchsuchen",
    "table.addFilter": "Filter hinzuf\xFCgen",
    "table.filterIs": "ist",
    "table.filterCondition": "Bedingung",
    "table.filterMore": "Weitere Aktionen f\xFCr den Filter {filter}",
    "table.deleteFilter": "Filter l\xF6schen",
    "table.filterValueSearch": "{filter}-Werte durchsuchen",
    "table.filterTypeToSearch": "Zum Suchen tippen",
    "table.filterSearching": "Suche l\xE4uft\u2026",
    "table.filterSearchFailed": "Die Suche ist fehlgeschlagen. Bitte erneut versuchen.",
    "table.filterNoMatches": "Keine Treffer.",
    "overlay.unavailable": "In der HubSpot-Ansicht nicht verf\xFCgbar \u2014 in HubSpot \xF6ffnen",
    "overlay.chipLabel": "Liest aus HubSpot",
    "overlay.chipAria": "Diese Installation liest Datens\xE4tze aus einem HubSpot-Spiegel statt aus nativen Tabellen. \xD6ffne Einstellungen \u2192 Overlay, um die Verbindung zu verwalten.",
    "overlay.refused": "Beim Lesen aus HubSpot nicht verf\xFCgbar \u2014 der Spiegel kann diesen Schreibvorgang nicht ausf\xFChren.",
    "overlay.filterUnsupported": "Dieser Filter oder diese Sortierung ist beim Lesen aus HubSpot nicht verf\xFCgbar \u2014 bitte entfernen und erneut versuchen.",
    "overlay.emptyOwnerHint": "Eine leere Liste bedeutet hier meist, dass die HubSpot-E-Mail des Owners keinem Workspace-Benutzer entspricht \u2014 nicht, dass das HubSpot-Portal leer ist.",
    "overlay.partialWriteBack": "Nur die Felder, die HubSpot akzeptiert, werden zur\xFCckgeschrieben \u2014 alles andere hier, einschlie\xDFlich Custom Fields und Owner, wird \xFCberhaupt nicht angewendet; der aktuelle Wert in HubSpot bleibt bestehen.",
    "overlay.title": "HubSpot-Spiegel",
    "overlay.sub": "Verbindet das f\xFChrende CRM des Workspaces, damit Datens\xE4tze aus dessen Spiegel statt aus nativen Tabellen gelesen werden.",
    "overlay.loading": "Lade die Anbieter-Verbindung\u2026",
    "overlay.notConfigured": "Overlay-Modus ist in diesem Deployment nicht konfiguriert.",
    "overlay.loadFailed": "Die Anbieter-Verbindung konnte nicht geladen werden.",
    "overlay.empty": "Kein f\xFChrendes System verbunden. Verbinde HubSpot, um Datens\xE4tze aus dessen Spiegel zu lesen.",
    "overlay.adminOnly": "Du hast keine Berechtigung, HubSpot zu verbinden.",
    "overlay.region": "Region",
    "overlay.regionEu1": "EU",
    "overlay.regionUs": "USA",
    "overlay.token": "Private-App-Token",
    "overlay.tokenHint": "Wird im Vault versiegelt; wird nie wieder angezeigt.",
    "overlay.connect": "HubSpot verbinden",
    "overlay.reconnect": "Erneut verbinden",
    "overlay.connectConfirmTitle": "HubSpot f\xFCr den ganzen Workspace verbinden?",
    "overlay.reconnectConfirmTitle": "HubSpot f\xFCr den ganzen Workspace erneut verbinden?",
    "overlay.connectConfirmBody": "Dies schaltet die Lesezugriffe aller Sitze sofort auf den HubSpot-Spiegel um, und Datens\xE4tze werden schreibgesch\xFCtzt, wo immer der Spiegel kein Schreiben unterst\xFCtzt. Dies betrifft die gesamte Installation, nicht nur die eigene Sitzung.",
    "overlay.statusActive": "Verbunden",
    "overlay.statusRevoked": "Widerrufen",
    "overlay.statusError": "Sync-Fehler",
    "overlay.connectedAt": "Verbunden {at}",
    "overlay.syncTitle": "Spiegel-Synchronisierung",
    "overlay.syncLoading": "Lade Sync-Status\u2026",
    "overlay.syncLoadFailed": "Sync-Status konnte nicht geladen werden.",
    "overlay.syncEmpty": "Noch nichts synchronisiert.",
    "overlay.syncStateFresh": "Aktuell",
    "overlay.syncStatePending": "Sync ausstehend",
    "overlay.syncStateStale": "Veraltet",
    "overlay.backfillDone": "Backfill abgeschlossen",
    "overlay.backfillPending": "Backfill l\xE4uft",
    "overlay.lastSynced": "Zuletzt synchronisiert {at}",
    "overlay.neverSynced": "Noch nie synchronisiert",
    "overlay.budgetTitle": "API-Budget",
    "overlay.budgetLoading": "Lade das Budget-Fenster\u2026",
    "overlay.budgetLoadFailed": "Das Budget-Fenster konnte nicht geladen werden.",
    "overlay.budgetHeadroom": "Spielraum: {headroom}",
    "overlay.budgetSources": "Force-Fresh {forceFresh} \xB7 Poller {poller} \xB7 Capture {capture}",
    "overlay.budgetSearch": "Such-API: {consumed} / {limit} pro Sekunde",
    "overlay.bandOk": "Gesund",
    "overlay.bandWarn": "N\xE4hert sich dem Limit",
    "overlay.bandShed": "Drosselt Last",
    "overlay.reconcile": "Jetzt synchronisieren",
    "overlay.reconcileQueued": "Abgleich eingereiht \u2014 der Worker holt ihn beim n\xE4chsten Poll ab (etwa alle 2 Minuten).",
    "overlay.disconnect": "Trennen",
    "overlay.disconnectTitle": "HubSpot trennen?",
    "overlay.disconnectBody": "Dies l\xF6scht die gespiegelten Daten und schaltet den Workspace zur\xFCck auf native Datens\xE4tze. Das Audit-Protokoll bleibt erhalten.",
    "overlay.userMap.title": "Nutzerzuordnung des Spiegels",
    "overlay.userMap.sub": "Wer jede Person im Workspace als {principal}-Nutzer ist. Diese Zuordnung entscheidet allein dar\xFCber, was sie im Spiegel sieht.",
    "overlay.userMap.cost": "Wer nicht zugeordnet ist, sieht \xFCberhaupt keine gespiegelten Datens\xE4tze \u2014 alle Listen bleiben leer.",
    "overlay.userMap.loading": "Lade die Nutzerzuordnung\u2026",
    "overlay.userMap.loadFailed": "Die Nutzerzuordnung konnte nicht geladen werden.",
    "overlay.userMap.adminOnly": "Du hast keine Berechtigung, die Zuordnung zu pr\xFCfen.",
    "overlay.userMap.notOverlay": "Dieser Workspace liest aus nativen Tabellen, es gibt also nichts zuzuordnen.",
    "overlay.userMap.notConfigured": "Overlay-Modus ist in diesem Deployment nicht konfiguriert.",
    "overlay.userMap.empty": "Dieser Workspace hat keine Nutzer zum Zuordnen.",
    "overlay.userMap.view": "Gruppierung",
    "overlay.userMap.viewByUser": "Nach Nutzer",
    "overlay.userMap.viewByOwner": "Nach {principal}-Nutzer",
    "overlay.userMap.principal.hubspot": "HubSpot",
    "overlay.userMap.principal.generic": "verbundenes CRM",
    "overlay.userMap.you": "Du",
    "overlay.userMap.matchEmail": "\xDCber E-Mail zugeordnet",
    "overlay.userMap.matchManual": "Manuell gesetzt",
    "overlay.userMap.map": "Zuordnen\u2026",
    "overlay.userMap.change": "\xC4ndern\u2026",
    "overlay.userMap.unmap": "Zuordnung aufheben",
    "overlay.userMap.cancel": "Abbrechen",
    "overlay.userMap.pickerLabel": "{principal}-Nutzer suchen",
    "overlay.userMap.truncated": "Das {principal}-Verzeichnis ist l\xE4nger als diese Liste \u2014 wen du hier nicht findest, liegt vielleicht hinter der Grenze.",
    "overlay.userMap.directoryFailed": "Das {principal}-Verzeichnis konnte nicht gelesen werden, deshalb l\xE4sst sich gerade niemand ausw\xE4hlen.",
    "overlay.userMap.notMapped": "Nicht zugeordnet",
    "overlay.userMap.chip.noEmailMatch": "Keine E-Mail-\xDCbereinstimmung",
    "overlay.userMap.chip.ambiguousEmail": "Mehrdeutige E-Mail",
    "overlay.userMap.chip.blockedByAdmin": "Von Admin aufgehoben",
    "overlay.userMap.chip.notYetSynced": "Noch nicht synchronisiert",
    "overlay.userMap.chip.directoryUnavailable": "Grund unbekannt",
    "overlay.userMap.reason.noEmailMatch": "Kein {principal}-Nutzer hat diese E-Mail-Adresse.",
    "overlay.userMap.reason.ambiguousEmail": "Zwei oder mehr {principal}-Nutzer teilen sich diese E-Mail-Adresse, eine automatische Zuordnung w\xE4re also nicht sicher.",
    "overlay.userMap.reason.blockedByAdmin": "Eine Admin-Person hat die Zuordnung aufgehoben; die automatische Zuordnung setzt sie nicht erneut.",
    "overlay.userMap.reason.notYetSynced": "Das {principal}-Verzeichnis f\xFChrt diese Person noch nicht.",
    "overlay.userMap.reason.directoryUnavailable": "Das {principal}-Verzeichnis konnte nicht vollst\xE4ndig gelesen werden, deshalb l\xE4sst sich kein Grund ableiten.",
    "overlay.userMap.staleChip": "Nicht mehr im {principal}-Verzeichnis",
    "overlay.userMap.staleNote": "Diese manuelle Zuordnung gew\xE4hrt keine Sichtbarkeit. Sie wird gemeldet, aber nie automatisch zur\xFCckgenommen \u2014 die Entscheidung bleibt bei dir.",
    "overlay.userMap.unmapTitle": "Zuordnung dieser Person aufheben?",
    "overlay.userMap.unmapSelfTitle": "Deine eigene Zuordnung aufheben?",
    "overlay.userMap.unmapBody": "{user} sieht dann keine gespiegelten Datens\xE4tze mehr, bis die Zuordnung wieder gesetzt ist.",
    "overlay.userMap.unmapSelfBody": "Du siehst dann keine gespiegelten Datens\xE4tze mehr, bis du wieder zugeordnet bist. Dieser Tab bleibt erreichbar, du kannst es hier r\xFCckg\xE4ngig machen.",
    "overlay.userMap.sharedSeat": "Geteilter Sitz \u2014 {count} Nutzer",
    "overlay.userMap.ownerEmpty": "Bisher ist niemand einem {principal}-Nutzer zugeordnet.",
    "overlay.userMap.unmappedCountOne": "1 Person ist nicht zugeordnet und fehlt hier \u2014 wechsle zu Nach Nutzer, um das zu beheben.",
    "overlay.userMap.unmappedCount": "{count} Personen sind nicht zugeordnet und fehlen hier \u2014 wechsle zu Nach Nutzer, um das zu beheben.",
    "overlay.userMap.partialView": "Diese Gruppierung und die Z\xE4hlung umfassen nur die bisher geladenen Nutzer. Lade mehr, um den Rest zu sehen.",
    "people.name": "Name",
    "people.email": "E-Mail",
    "people.capturedBy": "Erfasst von",
    "person.consent": "Einwilligung",
    "consent.grant": "Erteilen",
    "consent.withdraw": "Widerrufen",
    "consent.doubleOptIn": "Double-Opt-in anfordern",
    "consent.doiIssued": "Einmal-Token (nur einmal sichtbar):",
    "consent.doiExpires": "L\xE4uft ab",
    "consent.noRecord": "kein Eintrag",
    "consent.noPurposes": "Dieser Workspace erfasst noch keine Einwilligungszwecke.",
    "consent.defaultDeny": "Ausgehende Kommunikation ist pro Zweck standardm\xE4\xDFig gesperrt: ein Versand wird blockiert, sofern keine aktive, nachgewiesene Einwilligung f\xFCr diesen Zweck vorliegt. Eine Einwilligung f\xFCr einen Zweck berechtigt niemals einen anderen.",
    "consent.proofLog": "Nachweisprotokoll",
    "consent.proofEmpty": "F\xFCr diesen Zweck ist keine Einwilligungsentscheidung erfasst. Ein leeres Protokoll ist ehrlich, keine L\xFCcke.",
    "consent.sourceUnknown": "Quelle nicht erfasst",
    "consent.tokenLabel": "Best\xE4tigungs-Token",
    "consent.tokenHint": "Dieser Zweck ben\xF6tigt ein Double-Opt-in: Einmal-Token hier einf\xFCgen, damit die Einwilligung wirksam wird.",
    "consent.actorHuman": "Mensch",
    "consent.actorAgent": "Agent",
    "consent.actorSystem": "System",
    "consent.actorConnector": "Connector",
    "consent.actorUnknown": "Akteur nicht erfasst",
    "consent.purposesUnavailable": "Der Einwilligungszweck-Katalog konnte nicht geladen werden \u2014 welche Zwecke ein Double-Opt-in brauchen, l\xE4sst sich gerade nicht anzeigen.",
    "org.name": "Firma",
    "org.industry": "Branche",
    "org.size": "Gr\xF6\xDFe",
    "org.classification": "Typ",
    // Nur dort angeboten, wo es noch kein Partnerprogramm gibt: der Tab mit dem
    // Formular erscheint erst, wenn eines besteht — so entsteht das erste.
    // Wo der Account bei uns steht, und was er für uns ist — die zwei Fragen,
    // die die abgelöste Einstufung mit einem Wert beantworten wollte.
    "org.lifecycle": "Account-Status",
    "org.relationshipTypes": "Beziehung zu uns",
    "org.lifecycle.unknown": "Nicht eingesch\xE4tzt",
    "org.lifecycle.target": "Zielkunde",
    "org.lifecycle.prospect": "Interessent",
    "org.lifecycle.opportunity": "Chance",
    "org.lifecycle.customer": "Kunde",
    "org.lifecycle.former_customer": "Ehemaliger Kunde",
    "org.lifecycle.disqualified": "Disqualifiziert",
    "org.relType.customer": "Kunde",
    "org.relType.partner": "Partner",
    "org.relType.supplier": "Lieferant",
    "org.relType.investor": "Investor",
    "org.relType.portfolio_company": "Portfoliounternehmen",
    "org.relType.competitor": "Wettbewerber",
    "org.relType.other": "Sonstige",
    // Warum ein Fakt seinem eigenen Feld widerspricht. Der Fakt bleibt mit
    // seinem Beleg sichtbar — ein Mensch erkennt es, Ausblenden wäre schlechter.
    "co.factSuspect.phoneShapedLocation": "Sieht nach einer Telefonnummer aus",
    "co.factSuspect.notAPhone": "Sieht nicht nach einer Telefonnummer aus",
    "co.factSuspect.notAYear": "Sieht nicht nach einer Jahreszahl aus",
    "co.factSuspect.notAnEmail": "Sieht nicht nach einer E-Mail-Adresse aus",
    "co.factSuspect.notASize": "Sieht nicht nach einer Mitarbeiterzahl aus",
    // Die drei Aussagen, mit denen die Übersicht beginnt, und was das
    // Ausführen eines Vorschlags bedeutet.
    "co.strip.title": "Wo dieser Account steht",
    "co.strip.convertedAsOf": "{count} umgerechnet, Kurse vom {date}",
    "co.strip.noOpenDeals": "Keine offenen Deals",
    "co.strip.pipeline": "Offene Pipeline",
    "co.description.label": "Beschreibung",
    "co.description.placeholder": "Beschreiben, was dieses Unternehmen macht",
    "co.chip.linkedin": "LinkedIn",
    "co.strip.netInvoicedLifetime": "Netto fakturiert \xB7 gesamt",
    "co.strip.netInvoiced": "Netto fakturiert \xB7 12 Monate",
    "co.strip.overdue": "\xDCberf\xE4llig",
    "co.strip.finance": "Finanzen",
    "co.strip.financeUnknown": "\u2014",
    "co.strip.fin.noConnection": "Buchhaltung verbinden",
    "co.strip.fin.unmapped": "Noch keinem Kunden zugeordnet",
    "co.strip.fin.syncing": "Wird synchronisiert\u2026",
    "co.strip.fin.withheld": "Du darfst die Finanzdaten dieses Accounts nicht sehen",
    "co.strip.fin.staleFigure": "Zuletzt vor l\xE4ngerer Zeit synchronisiert \u2014 Datum pr\xFCfen",
    "co.strip.fin.errorFigure": "Letzte Synchronisierung fehlgeschlagen \u2014 evtl. nicht aktuell",
    "co.strip.fin.nothingBilled": "Noch nichts in Rechnung gestellt",
    "co.strip.fin.error": "Konnte nicht gelesen werden",
    "co.strip.fin.loading": "Wird geladen\u2026",
    "co.strip.unpriced": "Keine umrechenbaren Betr\xE4ge hinterlegt",
    "co.strip.pricedPartly": "{priced} von {total} Deals mit Betrag",
    "co.strip.expectedClose": "Erwarteter Abschluss",
    "co.strip.health": "Beziehung",
    "co.strip.healthOneSided": "Einseitig",
    "co.strip.healthBalanced": "Ausgeglichener Austausch",
    "co.strip.replyShare": "{percent}% des Austauschs kommt von ihnen",
    "co.strip.healthActive": "Im Gespr\xE4ch",
    "co.strip.healthQuiet": "Still geworden",
    "co.strip.noInboundEver": "Sie haben nie geschrieben",
    "co.strip.account": "Phase",
    "co.strip.engagement": "Wer am Zug ist",
    "co.strip.commercial": "Offene Arbeit",
    "co.strip.engagement.never_contacted": "Nie kontaktiert",
    "co.strip.engagement.active": "Im Gespr\xE4ch",
    "co.strip.engagement.waiting_on_them": "Warten auf sie",
    "co.strip.engagement.waiting_on_us": "Warten auf uns",
    "co.strip.engagement.dormant": "Still geworden",
    "co.strip.lastBoth": "Sie schrieben {inbound} \xB7 wir schrieben {outbound}",
    "co.strip.never": "nie",
    "co.strip.openDeals": "{count} offen",
    "co.strip.stalled": "{count} ins Stocken geraten",
    "co.suggest.act.draftReply": "Antwort entwerfen",
    "co.suggest.act.openDeal": "Deal \xF6ffnen",
    "co.suggest.act.addTask": "N\xE4chsten Schritt anlegen",
    // Ein Verlauf als ein Ereignis sagt zuerst, WAS er ist.
    "timeline.group.thread": "{count} Nachrichten",
    "timeline.group.threadOne": "1 Nachricht",
    "timeline.group.bulk": "an {count} Personen gesendet",
    "timeline.group.bulkOne": "an 1 Person gesendet",
    "timeline.group.expand": "\xD6ffnen",
    "timeline.group.collapse": "Schlie\xDFen",
    "timeline.group.openThread": "Ganzen Verlauf ansehen",
    "timeline.group.mayContinue": "kann fr\xFCher weitergehen",
    "tab.people": "Personen",
    "tab.deals": "Deals",
    "tab.tasks": "Aufgaben",
    "tab.timeline": "Verlauf",
    "tab.documents": "Dokumente",
    "tab.profile": "Profil",
    // Das Briefing nach den Fragen, die es beantwortet, und die Art jeder
    // Aussage — eine Einschätzung darf nicht wie ein Fakt wirken.
    "co.brief.section.snapshot": "Was sie sind",
    "co.brief.section.fit": "Warum es f\xFCr uns z\xE4hlt",
    "co.brief.section.health": "Wie es steht",
    "co.brief.section.activity": "Was passiert ist",
    "co.brief.section.next_step": "Was zu tun ist",
    "co.brief.nature.fact": "Fakt",
    "co.brief.nature.assessment": "Unsere Einsch\xE4tzung",
    "co.brief.nature.recommendation": "Vorschlag",
    "co.details.title": "Details",
    "co.details.address": "Adresse",
    "co.health.title": "Wie es steht",
    "co.health.empty": "F\xFCr dieses Unternehmen liegt noch keine Zustandsbewertung vor.",
    "co.health.dim.relationship": "Beziehung",
    "co.health.dim.commercial": "Gesch\xE4ftlich",
    "co.health.dim.payment": "Zahlung",
    "co.health.overall": "Gesamt",
    "co.health.ratedOf": "aus {rated} von 3",
    "co.health.rating.atRisk": "Gef\xE4hrdet",
    "co.health.rating.good": "Gut",
    "co.health.rating.strong": "Stark",
    "co.health.payment.overdue": "Aktuell ist Geld \xFCberf\xE4llig.",
    "co.health.payment.late": "Zahlt typisch {days} Tage nach F\xE4lligkeit.",
    "co.health.payment.onTime": "Zahlt p\xFCnktlich.",
    "co.health.sinceInbound": "Sie schrieben zuletzt vor {days} Tagen",
    "co.health.replyBalance": "{percent}% des Austauschs kam von ihnen",
    "co.health.activeContacts": "{count} Personen hier hatten je Kontakt",
    "co.health.openCommitments": "{count} offene Zusage(n)",
    "co.health.singleThreaded": "Ein Kontakt tr\xE4gt diesen Account",
    "org.partnerSetUp": "Partnerprogramm einrichten",
    // Die Einstufung, wie ein Leser sie sieht. Die Spalte speichert das Enum;
    // das Enum selbst anzuzeigen ("prospect") sagte einem deutschen Leser nichts.
    "org.class.prospect": "Interessent",
    "org.class.customer": "Kunde",
    "org.class.agency": "Agentur",
    "org.class.reseller": "Wiederverk\xE4ufer",
    "org.class.tech_vendor": "Technologieanbieter",
    "org.class.platform": "Plattform",
    "org.class.partner": "Partner",
    "org.class.competitor": "Wettbewerber",
    "org.class.other": "Sonstige",
    "org.class.explain": "Wie diese Firma zu euch steht \u2014 keine Phase in einem Deal.",
    "signal.kind.stalled_deal": "Deal steht",
    "signal.kind.champion_left": "Champion ist weg",
    "signal.kind.reengagement": "Wieder ansprechen",
    "signal.kind.buying_intent": "Kaufinteresse",
    "signal.kind.risk": "Risiko",
    "signal.kind.other": "Sonstiges",
    "signal.kind.contract_ended": "Vertrag endet",
    "signal.kind.new_opportunity": "Neue Chance",
    "signal.kind.commitment_made": "Etwas wurde zugesagt",
    "signal.kind.ghosted_thread": "Keine Antwort",
    "co.strip.signal": "Wissenswert",
    "co.routeIn.open": "Zugang",
    "co.routeIn.title": "Wer hier mit {name} spricht",
    "co.routeIn.none": "Bisher hat hier niemand geschrieben.",
    "co.routeIn.partial": "Unter den lesbaren Verbindungen kein Zugang \u2014 einige wurden zur\xFCckgehalten oder ausgelassen.",
    "co.routeIn.mayBeMore": "Einige Verbindungen wurden zur\xFCckgehalten oder ausgelassen \u2014 es kann weitere geben.",
    "co.routeIn.band.strong": "regelm\xE4\xDFig in Kontakt",
    "co.routeIn.band.some": "etwas Kontakt",
    "co.routeIn.band.faint": "kaum in Kontakt",
    "co.routeIn.band.unknown": "Kontakt vorhanden, noch kein Muster",
    "record.profile": "Profil",
    "record.context": "Kontext",
    "record.accountContext": "Account-Kontext",
    "co.pulse.created": "Erstellt {when}",
    "co.pulse.lastExchange": "Letzter Austausch {when}",
    "co.pulse.neverTouched": "Noch nie kontaktiert",
    "co.pulse.owner": "Betreut von",
    "co.pulse.strongestLead": "Zugang \xFCber",
    "co.pulse.strengthTail.one": "\u2014 der einzige Kontakt hier",
    "co.pulse.strengthTail.other": "\u2014 von {count} Kontakten hier",
    "co.owner.notInRoster": "Aktuell zugeordnet (nicht mehr in der Nutzerliste)",
    "co.pulse.unowned": "Nicht zugewiesen",
    "co.since.first": "Du \xF6ffnest diesen Account zum ersten Mal.",
    "co.partial": "Teile dieser Seite konnten nicht geladen werden; sie zeigt m\xF6glicherweise nicht alles zu diesem Account.",
    "evidence.explain": 'Herkunft von "{value}"',
    "evidence.fullHistory": "Vollst\xE4ndiger Verlauf",
    "co.section.unavailable": "Konnte nicht geladen werden \u2014 das ist m\xF6glicherweise nicht das ganze Bild",
    "finance.title": "Finanzen",
    "finance.titleHistorical": "Finanzen \xB7 historisch",
    "finance.none": "Nichts erfasst.",
    "finance.noConnection": "Keine Finanzquelle verbunden \u2014 verbinde eine, um zu sehen, was diesem Kunden berechnet wurde und ob er p\xFCnktlich zahlt",
    "finance.unmapped": "Verbunden, aber dieses Unternehmen ist noch keinem Kunden im Buchhaltungssystem zugeordnet",
    "finance.netInvoiced": "Netto fakturiert \xB7 12 Monate",
    "finance.openBalance": "Offen",
    "finance.overdue": "\xDCberf\xE4llig",
    "finance.behaviour": "Zahlungsverhalten",
    "finance.medianAfterDue": "Typisch {days} Tage nach F\xE4lligkeit",
    "finance.medianEarly": "Typisch {days} Tage fr\xFCher",
    "finance.col.invoice": "Rechnung",
    "finance.col.issued": "Ausgestellt",
    "finance.col.due": "F\xE4llig",
    "finance.col.paid": "Bezahlt",
    "finance.paidDaysLate": "{days} Tage zu sp\xE4t",
    "finance.overdueDays": "{days} Tage \xFCberf\xE4llig",
    "finance.col.amount": "Betrag",
    "finance.col.status": "Status",
    "finance.unnumbered": "Ohne Nummer",
    "finance.moreInvoices": "Weitere Rechnungen im Buchhaltungssystem",
    "finance.connect": "Finanzquelle verbinden",
    "finance.syncedFrom": "Aus {provider} \xB7 Stand {when}",
    "finance.fromNeverSynced": "Aus {provider} \xB7 noch nicht synchronisiert",
    "finance.status.draft": "Entwurf",
    "finance.status.open": "Offen",
    "finance.status.partiallyPaid": "Teilweise bezahlt",
    "finance.status.paid": "Bezahlt",
    "finance.status.overdue": "\xDCberf\xE4llig",
    "finance.status.disputed": "Strittig",
    "finance.status.credited": "Gutgeschrieben",
    "finance.status.void": "Storniert",
    "commercial.closes": "Abschluss {when}",
    "commercial.lastOffer": "Letztes Angebot \xB7 {deal}",
    "commercial.offerUnnumbered": "Angebot",
    "commercial.validUntil": "g\xFCltig bis {when}",
    "commercial.offer.draft": "Entwurf",
    "commercial.offer.sent": "Versendet",
    "commercial.offer.accepted": "Angenommen",
    "commercial.offer.rejected": "Abgelehnt",
    "commercial.offer.expired": "Abgelaufen",
    "commercial.offer.superseded": "Ersetzt",
    "co.coverage.contacts": "{count} Kontakte",
    "co.coverage.contactsAtLeast": "{count}+ Kontakte",
    "co.coverage.untried": "{count} nie angeschrieben",
    "co.coverage.gaps": "{count} Rollenl\xFCcken",
    "co.section.restricted": "Ausgeblendet \u2014 deine Rolle darf das nicht lesen",
    "co.section.unsupported": "In diesem Modus nicht verf\xFCgbar \u2014 das angebundene System f\xFChrt es nicht",
    "co.section.failed": "Dieser Abschnitt wurde nicht geladen.",
    "co.section.retry": "Erneut versuchen",
    "co.section.stale": "Zuletzt bekannte Werte \u2014 seitdem nicht aktualisiert",
    "co.section.staleAsOf": "Zuletzt bekannte Werte, Stand {when}",
    "co.section.partial": "Nur ein Teil der Liste",
    "co.section.partialCount": "{count} weitere nicht angezeigt",
    "co.next.title": "N\xE4chste Schritte",
    "co.next.empty": "Keine offene Aufgabe zu diesem Account.",
    "co.next.overdue": "\xDCberf\xE4llig",
    "co.next.due": "F\xE4llig {when}",
    "co.next.undated": "Ohne Datum",
    "co.next.done": "Als erledigt markieren",
    "co.next.assignee": "Zust\xE4ndig",
    "co.people.title": "Personen",
    "co.people.empty": "Noch kein Kontakt mit diesem Account verkn\xFCpft.",
    "co.people.singleThread": "Nur ein Kontakt \u2014 der Account h\xE4ngt an einer Person",
    "co.people.consentGranted": "Kontakt erlaubt",
    "co.people.consentWithdrawn": "Widerrufen",
    "co.people.consentUnknown": "Keine Einwilligung hinterlegt",
    "co.brief.title": "Der Account, kurz gefasst",
    "co.brief.unavailable": "Die Einsch\xE4tzung zu diesem Account konnte nicht geladen werden \u2014 das hier ist nicht das ganze Bild.",
    "co.brief.empty": "Zu diesem Account gibt es noch zu wenig, um etwas daraus zu lesen.",
    "co.brief.rewrite": "Neu schreiben",
    "co.brief.rewriting": "Wird geschrieben\u2026",
    "co.brief.by.model": "Von Margince geschrieben",
    "co.brief.by.deterministic": "Aus deinen Daten zusammengestellt",
    "co.brief.generatedAt": "Stand {when}",
    "co.growthFit.title": "Was sie dir wert sind",
    "co.growthFit.unavailable": "Diese Einsch\xE4tzung lie\xDF sich nicht lesen. An der Firma hat sich nichts ge\xE4ndert.",
    "co.growthFit.reassess": "Neu einsch\xE4tzen",
    "co.growthFit.reassessing": "Wird eingesch\xE4tzt\u2026",
    "co.growthFit.band.strong": "Passt gut",
    "co.growthFit.dim.industryFit": "Branchenpassung",
    "co.growthFit.dim.companySize": "Unternehmensgr\xF6\xDFe",
    "co.growthFit.dim.transformationNeed": "Ver\xE4nderungsbedarf",
    "co.growthFit.dim.access": "Zugang",
    "co.growthFit.band.moderate": "Passt teilweise",
    "co.growthFit.band.weak": "Passt kaum",
    "co.growthFit.band.unknown": "Zu wenig f\xFCr ein Urteil",
    "co.growthFit.completeness": "{present} von {expected} Angaben erfasst",
    "co.growthFit.missing": "Es fehlt noch: {inputs}.",
    "co.growthFit.capped": "Zur\xFCckgehalten: {reason}.",
    "co.growthFit.nextStep": "Als N\xE4chstes: {step}.",
    "co.growthFit.positive": "Was daf\xFCr spricht",
    "co.growthFit.negative": "Was dagegen spricht",
    "co.growthFit.whitespace": "Was sie bei dir noch nicht kaufen",
    "co.growthFit.objections": "Womit sie voraussichtlich dagegenhalten",
    "co.growthFit.angle": "Vorgeschlagener Ansatz",
    "co.writeEmail": "E-Mail schreiben",
    "co.dossier.title": "Was diese Firma ist",
    "co.dossier.unavailable": "Diese Beschreibung lie\xDF sich nicht lesen. An der Firma hat sich nichts ge\xE4ndert.",
    "co.dossier.empty": "Zu dieser Firma ist noch nichts erfasst. Lies ihre Website, oder f\xFCll das Profil unten aus.",
    "co.dossier.stale": "Vor \xFCber einem Monat gelesen",
    "co.dossier.rewrite": "Neu schreiben",
    "co.dossier.rewriting": "Wird geschrieben\u2026",
    "co.dossier.section.summary": "Kurz gesagt",
    "co.dossier.section.products_services": "Was sie verkaufen",
    "co.dossier.section.markets": "Wo und an wen",
    "co.dossier.section.buying_center": "Wer entscheidet",
    "co.dossier.section.differentiation": "Was sie auszeichnet",
    "co.dossier.section.firmographics": "Gr\xF6\xDFe, Alter und Registrierung",
    "co.evidence.unavailable": "Dieser Nachweis lie\xDF sich nicht lesen. Am Datensatz selbst hat sich nichts ge\xE4ndert.",
    "co.evidence.producedBy": "erfasst von {who}",
    "co.evidence.retrievedAt": "Gelesen {when}",
    "co.evidence.verifiedAt": "Von einer Person best\xE4tigt {when}",
    "co.evidence.confidence": "Das Modell war zu {percent}% sicher",
    "co.evidence.gaps": "Nicht erfasst: {fields}.",
    "co.evidence.kind.site_read": "Von ihrer Website gelesen",
    "co.evidence.kind.connector": "Aus einem angebundenen System",
    "co.evidence.kind.human": "Von einer Person eingetragen",
    "co.evidence.kind.migration": "Importiert",
    "co.evidence.kind.rule": "Abgeleitet",
    "co.brief.cite.deal": "Deal",
    "co.brief.cite.activity": "Aktivit\xE4t",
    "co.brief.cite.person": "Kontakt",
    "co.brief.cite.organization": "Account",
    "co.brief.cite.fact": "Fakt",
    "co.brief.cite.profile_field": "Profilfeld",
    "co.brief.cite.deal.many": "{count} Deals",
    "co.brief.cite.activity.many": "{count} Aktivit\xE4ten",
    "co.brief.cite.person.many": "{count} Kontakte",
    "co.brief.cite.organization.many": "{count} Accounts",
    "co.brief.cite.fact.many": "{count} Fakten",
    "co.brief.cite.profile_field.many": "{count} Profilfelder",
    "approval.kind.advance_deal": "Deal weiterbringen",
    "approval.kind.promote_lead": "Lead \xFCberf\xFChren",
    "approval.kind.close_date_correction": "Abschlussdatum korrigieren",
    "approval.kind.deal_follow_up": "Wiedervorlage zum Deal anlegen",
    "approval.kind.archive_record": "Datensatz archivieren",
    "approval.kind.merge_records": "Datens\xE4tze zusammenf\xFChren",
    "approval.kind.share_record": "Datensatz freigeben",
    "approval.kind.update_record": "Datensatz \xE4ndern",
    "approval.kind.create_record": "Datensatz anlegen",
    "approval.kind.send_email": "E-Mail senden",
    "approval.kind.book_meeting": "Termin buchen",
    "approval.kind.send_offer": "Angebot senden",
    "approval.kind.quota_release": "Einen Agenten weiterarbeiten lassen",
    "approval.kind.coldstart": "Neuen Account bef\xFCllen",
    "approval.kind.enrich": "Aus dem Web anreichern",
    "approval.kind.deepread": "Unternehmensseite lesen",
    "approval.kind.linkedin_match": "LinkedIn-Zuordnung",
    "approval.kind.site_lead": "Person von der Website aufnehmen",
    "approval.kind.capture_counterparty": "Person aus deiner Mail aufnehmen",
    "approval.kind.org_name_promotion": "Account umbenennen",
    "approval.kind.lifecycle_change": "Account-Phase",
    "approval.kind.fx_rate_proposal": "Wechselkurse aktualisieren",
    "approval.kind.ai_model_rate_proposal": "Modellpreise aktualisieren",
    "co.assistant.title": "Diesen Account befragen",
    "co.assistant.aiTag": "KI-gest\xFCtzt",
    "co.decisions.open": "{count} offene pr\xFCfen",
    "co.decisions.title": "Offene Entscheidungen",
    "co.decisions.group": "{count} \xD7 {kind}",
    "co.decisions.empty": "Hier wartet nichts auf eine Entscheidung.",
    "co.ask.title": "Margince fragen",
    "co.ask.q.whats_open": "Was ist hier offen?",
    "co.ask.q.meeting_prep": "Auf ein Gespr\xE4ch vorbereiten",
    "co.ask.q.whats_changed": "Was hat sich zuletzt ge\xE4ndert?",
    "co.ask.nothing": "Dazu ist nichts sichtbar, was das beantworten w\xFCrde.",
    "co.ask.failed": "Die Frage konnte nicht beantwortet werden \u2014 bitte erneut versuchen.",
    "co.suggest.title": "Das lohnt sich als N\xE4chstes",
    "co.suggest.kind.no_reply": "Keine Antwort",
    "co.suggest.kind.stalled_deal": "Deal steht",
    "co.suggest.kind.no_next_step": "Nichts geplant",
    "co.suggest.kind.lifecycle_conflict": "Widerspruch im Datensatz",
    "co.suggest.more": "{count} weitere hier nicht gezeigt.",
    "co.suggest.dismiss": "Nicht jetzt",
    "co.suggest.dismissFailed": "Konnte nicht ausgeblendet werden \u2014 es wird weiter angezeigt",
    "co.suggest.viewTasks": "Aufgaben ansehen",
    "co.suggest.commitment.overdueCount": "{count} \xFCberf\xE4llig",
    "co.suggest.commitment.openCount": "{count} offen",
    "co.suggest.commitment.overdueAtLeast": "{count}+ \xFCberf\xE4llig",
    "co.suggest.commitment.openAtLeast": "{count}+ offen",
    "co.deals.title": "Deals",
    "co.deals.empty": "Kein offener Deal zu diesem Account.",
    "co.deals.wonLifetime": "Bisher gewonnen",
    "co.deals.lostCount": "{count} verloren",
    "co.deals.noStage": "Keine Phase",
    "co.commercial.title": "Kommerziell",
    "co.commercial.lostFigure": "Verlorene Deals",
    "co.commercial.allDeals": "Alle Deals",
    "co.commercial.truncated": "Dieser Account hat mehr offene Deals, als hier Platz haben. \xD6ffnen Sie Alle Deals, um den Rest zu sehen.",
    "co.connections.title": "Verbindungen",
    "co.connections.empty": "Noch nichts mit diesem Account verkn\xFCpft.",
    "co.connections.ourSide": "Auf unserer Seite",
    "co.connections.theirSide": "Bei diesem Account",
    "co.connections.expand": "Gr\xF6\xDFer ansehen",
    "co.connections.collapse": "Schlie\xDFen",
    "co.connections.introPath": "Weg hinein",
    "co.connections.more": "{count} weitere hier nicht gezeigt.",
    "co.connections.withheld": "F\xFCr Sie nicht sichtbar: {groups}",
    "co.connections.rel.employment": "arbeitet hier",
    "co.connections.rel.has_deal": "offener Deal",
    "co.connections.rel.deal_stakeholder": "Stakeholder in einem Deal",
    "co.connections.rel.parent": "Muttergesellschaft",
    "co.connections.rel.child": "Tochtergesellschaft",
    "co.connections.rel.partner_of.counterparty": "Partner bei diesem Account",
    "co.connections.rel.partner_of.owner": "dieser Account ist ihr Partner",
    "co.connections.rel.referred_by.counterparty": "hat diesen Account empfohlen",
    "co.connections.rel.referred_by.owner": "von diesem Account empfohlen",
    "co.connections.rel.owns": "betreut diesen Account",
    "co.connections.rel.in_contact_with": "im Austausch",
    "co.connections.noSignal": "noch kein Signal",
    "linkedinImport.title": "LinkedIn-Kontakte",
    "linkedinImport.sub": "Eigenen Export importieren und sehen, wen das Team bereits kennt",
    "linkedinImport.explainer": "LinkedIn stellt Ihnen unter Einstellungen \u2192 Datenschutz \u2192 Kopie Ihrer Daten eine Connections.csv bereit. Hochgeladen zeigt sie, wer im Team bereits jemanden im Unternehmen kennt. Die Kontakte werden NICHT zu Personen: Sie erscheinen weder in Suche noch in Listen oder Kontaktseiten, und niemand kann ihnen schreiben.",
    "linkedinImport.profileLabel": "Ihre LinkedIn-Profil-URL",
    "linkedinImport.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "linkedinImport.saveProfile": "Profil speichern",
    "linkedinImport.connectedNote": "Verbunden. Importierte Kontakte werden diesem Profil zugeordnet, damit das CRM sagen kann, welche Kollegin jemanden kennt \u2014 und nicht nur, dass \u201Edas Unternehmen\u201C ihn kennt.",
    "linkedinImport.notConnectedNote": "Noch nicht verbunden. Mit Ihrer Profil-URL werden importierte Kontakte Ihnen namentlich zugeordnet.",
    "linkedinImport.whichFile": "Gesucht ist die Datei Connections.csv \u2014 das Export-Archiv enth\xE4lt ein Dutzend weitere.",
    "linkedinImport.choose": "Connections.csv ausw\xE4hlen",
    "linkedinImport.noMatchesYet": "Noch keine Treffer, und das ist in einem neuen Workspace normal: Ihre Kontakte werden mit den Personen abgeglichen, die das CRM kennt, und die entstehen erst beim Lesen Ihrer E-Mails. Der Abgleich l\xE4uft st\xFCndlich erneut, Treffer erscheinen also nach und nach.",
    "linkedinImport.working": "Export wird gelesen\u2026",
    "linkedinImport.imported": "Kontakte importiert",
    "linkedinImport.confirmed": "Einer Person zugeordnet",
    "linkedinImport.suggested": "Wartet auf Ihre Best\xE4tigung",
    // Die Prüfliste und die Reichweiten-Tabelle (ADR-0078 §2.1b).
    "linkedinReach.title": "Wohin Ihr Netzwerk reicht",
    "linkedinReach.sub": "Firmen im CRM, bei denen Sie bereits jemanden kennen \u2014 die meisten Verbindungen zuerst.",
    "linkedinReach.empty": "Noch keine Ihrer Verbindungen arbeitet bei einer erfassten Firma.",
    "linkedinReach.allUnresolved": "Alle {unresolved} Ihrer Verbindungen arbeiten bei Firmen, die noch nicht erfasst sind.",
    "linkedinReach.account": "Firma",
    "linkedinReach.connections": "Sie kennen",
    "linkedinReach.onFile": "Bereits Personen",
    "linkedinReach.onFileOf": "{onFile} von {total}",
    "linkedinReach.footnote": "{shown} von {total} Firmen angezeigt. {unresolved} Verbindungen arbeiten bei einer Firma, die noch nicht erfasst ist.",
    "linkedinImport.skipped": "\xDCbersprungen (kein verwertbarer Name)",
    "co.connections.rel.co_sell_with": "gemeinsamer Vertrieb",
    "co.connections.group.contacts": "Kontakte",
    "co.connections.group.deals": "Deals",
    "co.connections.group.our_side": "wer hier verbunden ist",
    "co.connections.group.intro_path": "der warme Einstieg",
    "co.signals.title": "Signale",
    "co.signals.empty": "Kein offenes Signal zu diesem Account.",
    "co.chronology.label": "Was im Verlauf angezeigt wird",
    "co.chronology.activities": "Aktivit\xE4ten",
    "co.chronology.changes": "\xC4nderungen",
    "co.chronology.all": "Alles",
    "co.chronology.changesEmpty": "Seit dem Anlegen wurde kein Feld dieses Datensatzes ge\xE4ndert.",
    "co.chronology.allEmpty": "Zu diesem Account ist noch nichts passiert.",
    "co.chronology.truncated": "\xC4ltere Eintr\xE4ge fehlen hier \u2014 es gibt mehr von beidem, als diese Ansicht in eine Reihenfolge bringen kann. W\xE4hle Aktivit\xE4ten oder \xC4nderungen, um weiter zur\xFCckzulesen.",
    "co.chronology.truncatedActivities": "Dieser Account hat mehr Aktivit\xE4ten, als hier hineinpassen. Gezeigt werden nur die neuesten.",
    "timeline.sent": "Gesendet",
    "timeline.received": "Erhalten",
    "timeline.textMore": "Lesen",
    "timeline.textLess": "Weniger",
    "co.profileField.display_name": "Firmenname",
    "co.profileField.offer_summary": "Was sie verkaufen",
    "co.profileField.icp": "An wen sie verkaufen",
    "co.profileField.buying_center": "Wer dort entscheidet",
    "co.profileField.value_proposition": "Was sie versprechen",
    "co.profileField.usp": "Wodurch sie sich abheben",
    "co.profileField.customer_pains": "Welches Problem sie l\xF6sen",
    "co.profileField.desired_outcomes": "Welches Ergebnis sie versprechen",
    "co.profileField.buying_intents": "Was einen Kauf ausl\xF6st",
    "co.profileField.common_objections": "Einw\xE4nde, die sie h\xF6ren",
    "co.profileField.sales_motion": "Wie sie verkaufen",
    "co.profileField.legal_name": "Eingetragener Name",
    "co.profileField.registered_address": "Eingetragene Anschrift",
    "co.profileField.register_vat": "Register / USt-IdNr.",
    "co.profileField.industry": "Branche",
    "co.profileField.history": "Historie",
    "co.profile.title": "Firmenprofil",
    "co.reach.window": "Kontaktstatus der letzten 90 Tage",
    "co.reach.answered": "Antwortet",
    "co.reach.silent": "Keine Antwort",
    "co.reach.untried": "Nie angesprochen",
    "co.role.set": "Rolle festlegen",
    "co.role.setOn": "Was ist {name} in diesem Deal?",
    "co.role.explain": "Der Champion setzt sich f\xFCr euch ein, wenn ihr nicht im Raum seid. Der wirtschaftliche Entscheider unterschreibt. Beide zu benennen macht aus einer Kontaktliste ein Bild der Entscheidung.",
    "co.role.onDeal": "In welchem Deal",
    "co.role.role": "Rolle",
    "co.role.champion": "Champion",
    "co.role.economic_buyer": "wirtschaftlicher Entscheider",
    "co.role.blocker": "Bremser",
    "co.role.influencer": "Einflussnehmer",
    "co.role.user": "Anwender",
    "co.people.missing": "F\xFCr den offenen Deal ist noch kein {roles} benannt \u2014 leg die Rolle bei der Person fest, die es ist.",
    "co.people.untriedHint": "{count} Personen hier wurden nie angesprochen.",
    "co.people.untriedHintOne": "Eine Person hier wurde nie angesprochen.",
    "co.evidence.extractedUnconfirmed": "KI-extrahiert \xB7 noch nicht best\xE4tigt",
    "co.evidence.previous": "Vorherige Aussage",
    "co.evidence.next": "N\xE4chste Aussage",
    "co.evidence.title": "Woher das stammt",
    "co.relationships.title": "Verkn\xFCpfte Personen und Firmen",
    "co.tools.title": "Daten & Werkzeuge",
    "co.prep.title": "Bevor du mit ihnen sprichst",
    "co.prep.sparse": "Zu diesem Account gibt es kaum Historie. Es l\xE4sst sich daraus nichts vorbereiten.",
    "co.prep.withheld": "Teile dieses Accounts sind f\xFCr dich nicht sichtbar. Diese Einsch\xE4tzung ist deshalb unvollst\xE4ndig.",
    "co.read.lastTouch": "Der letzte Kontakt war vor {days} Tagen.",
    "co.read.lastTouchOne": "Der letzte Kontakt war gestern.",
    "co.read.neverTouched": "Mit diesem Account hatte bisher niemand Kontakt.",
    "co.read.newActivityOne": "Ein neuer Vorgang seit deinem letzten Besuch.",
    "co.read.newActivityMany": "{count} neue Vorg\xE4nge seit deinem letzten Besuch.",
    "co.read.dealMovedOne": "Ein Deal hat seit deinem letzten Besuch die Phase gewechselt.",
    "co.read.dealMovedMany": "{count} Deals haben seit deinem letzten Besuch die Phase gewechselt.",
    "co.read.unansweredOne": "Du hast in den letzten {days} Tagen einen Kontakt hier angeschrieben, ohne Antwort.",
    "co.read.unansweredMany": "Du hast in den letzten {days} Tagen {count} Kontakte hier angeschrieben, keiner hat geantwortet.",
    "co.read.noContacts": "Du kennst bei diesem Account noch niemanden.",
    "co.read.singleThread": "Nur bei {name} sind in den letzten {days} Tagen E-Mails, Anrufe oder Termine erfasst.",
    "co.read.oneContact": "{name} ist dein einziger Zugang zu diesem Account.",
    "co.read.noChampion.one": "Am offenen Deal ist kein Champion benannt.",
    "co.read.noChampion.other": "An keinem der offenen Deals ist ein Champion benannt.",
    "co.read.stalled": "{name} kommt nicht voran.",
    "co.read.noOpenDeal": "Kein offener Deal, und bisher nichts gewonnen.",
    "co.read.noOpenDealCustomer": "Aktuell kein offener Deal. Der Account hat aber schon gekauft.",
    "co.read.overdueOne": "\xDCberf\xE4llig: {subject}",
    "co.read.overdueMany": "{count} Zusagen sind hier \xFCberf\xE4llig.",
    "co.read.noNextStep": "F\xFCr diesen Account ist nichts N\xE4chstes geplant.",
    "co.factField.founded_year": "Gegr\xFCndet",
    "co.factField.employee_range": "Mitarbeitende",
    "co.factField.phone": "Telefon",
    "co.factField.contact_email": "Kontakt-E-Mail",
    "co.factField.location": "Standort",
    "co.factField.service": "Leistung",
    "co.factField.product": "Produkt",
    "co.factField.capability": "F\xE4higkeit",
    "co.factField.served_industry": "Bedient",
    "co.factField.company_size": "Gr\xF6\xDFe",
    "co.factField.geography": "Region",
    "co.factField.language": "Sprache",
    "co.factField.certification": "Zertifizierung",
    "co.factField.partner": "Partner",
    "co.factField.named_customer": "Kunde",
    "co.factField.technology": "Technologie",
    "co.factField.quantified_outcome": "Ergebnis",
    "co.facts.showAll": "Alle {count} anzeigen",
    "co.facts.showLess": "Weniger anzeigen",
    "co.facts.title": "Kurzfakten",
    "co.tags.lists": "Listen",
    "co.tags.tags": "Tags",
    "co.tags.noLists": "Auf keiner Liste.",
    "co.tags.noTags": "Keine Tags vergeben.",
    "co.deal.new": "Neuer Deal",
    "co.tags.apply": "Tag hinzuf\xFCgen",
    "co.tags.pick": "Tag-Name",
    "co.lists.add": "Zu Liste hinzuf\xFCgen",
    "co.lists.pick": "Listenname",
    "co.recent.title": "Letzte Aktivit\xE4t",
    "co.recent.empty": "Noch nichts mit ihnen erfasst.",
    "co.recent.viewHistory": "Verlauf ansehen",
    "co.tags.title": "Listen & Tags",
    "co.tags.empty": "Auf keiner Liste, keine Tags vergeben.",
    "co.timeline.filterKind": "Nach Typ filtern",
    "co.timeline.filterAll": "Alle Typen",
    "co.timeline.filterPerson": "Nach Person filtern",
    "co.timeline.allPeople": "Alle",
    "co.timeline.via": "Betrifft",
    "co.timeline.empty": "Zu diesem Account ist noch nichts erfasst.",
    "co.overlayFallback": "Dieser Account wird aus dem verbundenen f\xFChrenden System bedient; die Firmenansicht wird hier nicht zusammengestellt. \xD6ffne ihn dort f\xFCr das vollst\xE4ndige Bild.",
    "org.firmographics": "Firmendaten",
    "org.domains": "Domains",
    "org.firmographicsEmpty": "Noch nichts gelesen \u2014 belegte Profilfelder erscheinen hier, sobald eine Website-Auswertung sie best\xE4tigt.",
    "org.facts": "Von der Website gelesene Fakten",
    "org.factCategory.company": "Unternehmen",
    "org.factCategory.offering": "Angebot",
    "org.factCategory.market": "Markt",
    "org.factCategory.signal": "Signale",
    "lead.score": "Score",
    "lead.status": "Status",
    "lead.segregated": "Leads bleiben vom Kontaktgraphen getrennt, bis du sie \xFCbernimmst",
    "lead.promote": "Zum Kontakt machen",
    "lead.promoteIneligible": "braucht eine E-Mail und einen offenen Status",
    "lead.filterStatus": "Status",
    "lead.filterStatusAll": "Alle Status",
    "lead.statusNew": "Neu",
    "lead.statusWorking": "In Bearbeitung",
    "lead.statusPromoted": "\xDCbernommen",
    "lead.statusDisqualified": "Disqualifiziert",
    "lead.disqualified": "Disqualifiziert",
    "lead.status.new": "Neu",
    "lead.status.working": "In Bearbeitung",
    "lead.setStatus": "Status",
    "lead.explainScore": "Score erkl\xE4ren",
    "lead.scoreOverridden": "Manuell \xFCberschrieben: {reason}",
    "lead.machineScore": "Maschinen-Score war {score}",
    "lead.overrideScore": "Score \xFCberschreiben",
    "lead.clearOverride": "\xDCberschreibung aufheben",
    "lead.overrideReason": "Begr\xFCndung",
    "lead.machineComputed": "Maschinell berechneter Score",
    "lead.owner": "Verantwortlich: {owner}",
    "lead.ownerYou": "Sie",
    "lead.overriddenBadge": "\xFCberschrieben",
    "lead.unassigned": "Nicht zugewiesen",
    "lead.assignToMe": "Mir zuweisen",
    "lead.saveOverride": "\xDCberschreibung speichern",
    "lead.overrideScoreValue": "Score",
    "lead.promoteDialog": "Zum Kontakt machen",
    "lead.trigger": "Ausl\xF6ser der \xDCbernahme",
    "lead.trigger.inboundReply": "Eingehende Antwort",
    "lead.trigger.meetingBooked": "Termin gebucht",
    "lead.trigger.meetingHeld": "Termin stattgefunden",
    "lead.trigger.humanQualify": "Manuell qualifiziert",
    "lead.evidenceNote": "Beleg-Notiz (optional)",
    "lead.promoteConfirm": "\xDCbernehmen",
    "deals.viewBoard": "Board",
    "deals.viewTable": "Tabelle",
    "deals.amount": "Wert",
    "deals.lastSignal": "Letztes Signal",
    "deals.lastSignalNone": "noch kein Signal",
    "deals.stage": "Phase",
    "deals.close": "Erwarteter Abschluss",
    "deals.confirmAdvance": "Nach {stage} verschieben?",
    "deals.confirmTerminal": "Damit wird der Deal als {status} geschlossen. Erst best\xE4tigen \u2014 bis dahin passiert nichts.",
    "deals.lostReason": "Verlustgrund",
    "deals.confirm": "Best\xE4tigen",
    "deals.cancel": "Abbrechen",
    "deals.advanced": "Nach {stage} verschoben",
    "deal.pendingApprovals": "Wartet auf deine Best\xE4tigung",
    "deal.stakeholders": "Beteiligte",
    "deal.edit": "Deal bearbeiten",
    "deal.ownerKeep": "Aktuellen Inhaber behalten",
    "deal.ownerMe": "Mir zuweisen",
    "deal.ownerUnassign": "Zuweisung aufheben",
    "deal.partnerOrg": "Partnerorganisation",
    "deal.forecastCategory": "Forecast-Kategorie",
    "deal.waitUntil": "Warten bis",
    "deal.fxBase": "Basis {value} \xB7 Kurs {rate} vom {date}",
    "deal.archive": "Deal archivieren",
    "deal.archiveConfirm": "Durch das Archivieren wird dieser Deal aus der aktiven Pipeline entfernt. Dies kann in der Oberfl\xE4che nicht r\xFCckg\xE4ngig gemacht werden.",
    "deal.reopen": "Wieder \xF6ffnen",
    "deal.reopenPick": "Diesen Deal in eine offene Phase zur\xFCcksetzen",
    "deal.reopenConfirm": "Wieder \xF6ffnen",
    "deal.fcCommit": "Commit",
    "deal.fcBestCase": "Best Case",
    "deal.fcPipeline": "Pipeline",
    "deal.fcOmitted": "Ausgeschlossen",
    "deals.pipeline": "Pipeline",
    "deals.filterStalled": "Nur ins Stocken geraten",
    "deals.filterOwnerMe": "Meine Deals",
    "deals.filterPartnerSourced": "\xDCber Partner",
    "deals.filterStageAll": "Alle Phasen",
    "deals.filterOrgAll": "Alle Firmen",
    "deals.filterStalledAll": "Alle Deals",
    "deals.filterOwnerAll": "Alle Inhaber",
    "deals.filterPartnerAll": "Alle Quellen",
    "deals.sortNewest": "Neueste",
    "deals.sortClose": "Abschlussdatum",
    "deals.sortAmount": "Gr\xF6\xDFte",
    "deals.unit": "Deals",
    "deals.capped": "Zeigt die bisher geladenen Deals. Grenzen Sie die Liste ein, um die \xFCbrigen zu erreichen.",
    "deal.offers": "Angebote",
    "deal.newOffer": "Neues Angebot",
    "deal.offerNumber": "Angebots-Nr.",
    "deal.offerRevision": "Rev.",
    "deal.offersEmpty": "Noch keine Angebote",
    "offer.revision": "Revision {revision}",
    "offer.backToDeal": "Zur\xFCck zum Deal",
    "offer.totals": "Summen",
    "offer.net": "Netto",
    "offer.tax": "Steuer",
    "offer.gross": "Brutto",
    "offer.edit": "Kopfdaten bearbeiten",
    "offer.currency": "W\xE4hrung",
    "offer.buyerOrg": "K\xE4ufer-Organisation",
    "offer.buyerOrgConfirm": "K\xE4ufer-Organisation: {name}",
    "offer.template": "Vorlage",
    "offer.validUntil": "G\xFCltig bis",
    "offer.introText": "Einleitungstext",
    "offer.termsText": "Bedingungen",
    "offer.lines": "Positionen",
    "offer.addLine": "Position hinzuf\xFCgen",
    "offer.position": "Pos.",
    "offer.description": "Beschreibung",
    "offer.unit": "Einheit",
    "offer.quantity": "Menge",
    "offer.unitPrice": "Einzelpreis",
    "offer.discountPct": "Rabatt %",
    "offer.taxRate": "Steuer %",
    "offer.lineTotal": "Positionssumme",
    "offer.unpriced": "kein Preis \u2014 von der Summe ausgeschlossen",
    "offer.removeLine": "Entfernen",
    "offer.pickProduct": "Produkt w\xE4hlen",
    "offer.pickProductConfirm": "Produkt: {name}",
    "offer.send": "Senden",
    "offer.sendConfirm": "Dieses Angebot an den K\xE4ufer senden?",
    "offer.sendBody": "Das Angebot wird schreibgesch\xFCtzt, bis der K\xE4ufer antwortet.",
    "offer.accept": "Annehmen",
    "offer.acceptConfirm": "Dieses Angebot als angenommen markieren?",
    "offer.acceptBody": "Betrag und W\xE4hrung des Deals werden an dieses Angebot angeglichen.",
    "offer.reject": "Ablehnen",
    "offer.rejectConfirm": "Dieses Angebot als abgelehnt markieren?",
    "offer.rejectReason": "Grund (optional)",
    "offer.regenerate": "Revision neu generieren",
    "offer.aiDisclosureTitle": "KI-gest\xFCtzter Hinweis",
    "offer.diffAdded": "{count} Position(en) hinzugef\xFCgt",
    "offer.diffRemoved": "{count} Position(en) entfernt",
    "offer.diffChanged": "{count} Position(en) ge\xE4ndert",
    "offer.renderPdf": "PDF erzeugen",
    "offer.viewPdf": "PDF ansehen",
    "offer.pdfUnavailable": "PDF-Erzeugung auf diesem Deployment nicht verf\xFCgbar.",
    "inbox.sub": "alles Vorgemerkte wartet auf deine Entscheidung \u2014 ohne sie l\xE4uft nichts",
    "inbox.expires": "l\xE4uft ab {at}",
    "inbox.viaTool": "\xFCber {verb}",
    "inbox.approveEdited": "Bearbeitet \xFCbernehmen",
    "inbox.reject": "Ablehnen",
    "inbox.tab.pending": "Ausstehend",
    "inbox.tab.decided": "Entschieden",
    "inbox.rejectReason": "Begr\xFCndung",
    "inbox.rejectReasonHint": "Wird mit der Person geteilt, f\xFCr die dies vorgemerkt wurde.",
    "inbox.tokenTitle": "Freigabe-Token",
    "inbox.tokenOnce": "Jetzt kopieren \u2014 dieses Token wird nur einmal angezeigt.",
    "inbox.copy": "Kopieren",
    "inbox.copied": "Kopiert",
    "inbox.tokenDone": "Fertig",
    "inbox.dismiss": "Schlie\xDFen",
    "inbox.versionSkew": "Dieser Datensatz hat sich seit dem Vormerken ge\xE4ndert \u2014 bitte neu vormerken.",
    "inbox.reRead": "Neu einlesen",
    "inbox.alreadyDecided": "Bereits entschieden \u2014 hier gibt es nichts mehr zu tun.",
    "inbox.expired": "Abgelaufen",
    "inbox.expiresIn": "l\xE4uft ab in {countdown}",
    "inbox.detail": "Freigabe-Detail",
    "inbox.status.approved": "Genehmigt",
    "inbox.status.rejected": "Abgelehnt",
    "inbox.status.expired": "Abgelaufen",
    "home.brief": "Morgenbriefing",
    "home.sub": "aus echten Signalen sortiert \u2014 Vorgemerktes zuerst",
    "home.staged": "Wartet auf dich",
    "home.stalled": "Deals, die stocken",
    "home.queue": "Heute dran",
    "home.asOf": "Stand {at}",
    "home.refresh": "Briefing aktualisieren",
    "home.refreshing": "Sortiere neu\u2026",
    "home.generate": "Erstes Briefing erstellen",
    "home.noneTitle": "Noch kein Briefing",
    "home.noneBody": "Dein Morgenbriefing sortiert die Deals, die deine erste Stunde verdienen \u2014 Gewinnchance, Umsatz, Timing, Momentum und N\xE4he, jeder Faktor mit Beleg. Erstell den ersten Lauf, sobald offene Deals da sind.",
    "home.honestShort": "Nur {count} Deals haben die Schwelle geschafft \u2014 die Liste wird nie aufgef\xFCllt.",
    "home.overflow": "{shown} von {count} qualifizierten Deals \u2014 ehrlich kurz, oben die besten.",
    "home.quietRun": "Heute Morgen hat nichts die Schwelle geschafft. Keine erfundene Dringlichkeit \u2014 genie\xDF die Ruhe.",
    "home.act": "Erledigt",
    "home.dismiss": "Ausblenden",
    "home.actedState": "erledigt",
    "home.dismissedState": "ausgeblendet",
    "home.why": "Warum das oben steht",
    "home.evidence": "{count} Belege",
    "home.evidenceOne": "1 Beleg",
    "home.score": "Score {pct} %",
    "home.openDeal": "Deal \xF6ffnen",
    "home.factorWinnability": "Gewinnchance",
    "home.factorRevenue": "Umsatz",
    "home.factorTiming": "Timing",
    "home.factorMomentum": "Momentum",
    "home.factorWarmth": "N\xE4he",
    "home.digest": "\xDCber Nacht erfasst",
    "home.digestFor": "Digest vom {date}",
    "home.digestSynced": "E-Mails synchronisiert",
    "home.digestPeople": "Personen angelegt",
    "home.digestOrgs": "Firmen angelegt",
    "home.digestApprovals": "Genehmigungen offen",
    "home.digestDedupe": "Dubletten zu pr\xFCfen",
    "home.digestClassify": "\xDCber Nacht einsortiert: {commitments} Zusagen \xB7 {meetings} Termine \xB7 {noise} Rauschen",
    "enrich.title": "Von der Website lesen",
    "enrich.sub": "belegt oder weggelassen \u2014 f\xFCllt nur leere Felder, und nur nach deiner Freigabe",
    "enrich.cta": "Jetzt lesen",
    "enrich.reading": "Liest\u2026",
    "enrich.staged": "Vorgemerkt \u2014 noch nichts geschrieben. \xDCbernimm es im Eingang; nur leere Felder werden gef\xFCllt.",
    "enrich.toInbox": "Eingang \xF6ffnen",
    "enrich.from": "gelesen von {url}",
    "deepread.title": "Ganze Website lesen",
    "deepread.sub": "Liest bis zu 12 Seiten der Firmenwebsite. Funde werden zur Pr\xFCfung vorgemerkt \u2014 nichts wird geschrieben, bis du \xFCbernimmst.",
    "deepread.cta": "Ganze Website lesen",
    "deepread.starting": "Startet\u2026",
    "deepread.unavailable": "Website-Lesen ist auf diesem Server nicht eingerichtet.",
    "deepread.statusQueued": "In Warteschlange",
    "deepread.statusDeferred": "Wartet auf KI-Budget",
    "deepread.statusRunning": "Liest\u2026",
    "deepread.statusDone": "Fertig",
    "deepread.statusPartial": "Fr\xFCh beendet",
    "deepread.statusFailed": "Fehlgeschlagen",
    "deepread.statusCancelled": "Abgebrochen",
    "deepread.resumesAt": "Wird automatisch am {when} fortgesetzt.",
    "deepread.pagesSoFar.one": "{count} Seite gelesen",
    "deepread.pagesSoFar.other": "{count} Seiten gelesen",
    "deepread.stoppedEarly": "Fr\xFCh beendet: {reason}",
    "deepread.stopBudget": "Modellbudget",
    "deepread.stopPageCap": "Seitenlimit",
    "deepread.stopByteCap": "Gr\xF6\xDFenlimit",
    "deepread.stopDeadline": "Zeitlimit",
    "deepread.factCount.one": "{count} belegter Fakt vorgemerkt",
    "deepread.factCount.other": "{count} belegte Fakten vorgemerkt",
    "deepread.pagesRead": "Gelesene Seiten",
    "deepread.skippedPages": "\xDCbersprungene Seiten",
    "deepread.skipRobots": "robots.txt",
    "deepread.skipOffDomain": "au\xDFerhalb der Domain",
    "deepread.skipPageCap": "Seitenlimit",
    "deepread.skipByteCap": "Gr\xF6\xDFenlimit",
    "deepread.skipUnreadable": "nicht lesbar",
    "deepread.proposals": "{count} Vorschl\xE4ge warten auf deine Pr\xFCfung",
    "deepread.proposalsOne": "1 Vorschlag wartet auf deine Pr\xFCfung",
    "deepread.kindHome": "Startseite",
    "deepread.kindImpressum": "Impressum",
    "deepread.kindAbout": "\xDCber uns",
    "deepread.kindTeam": "Team",
    "deepread.kindServices": "Leistungen",
    "deepread.kindProducts": "Produkte",
    "deepread.kindContact": "Kontakt",
    "deepread.kindOther": "Sonstiges",
    "create.cancel": "Abbrechen",
    "create.multiselect.required": "Erforderlich \u2013 mindestens eine Option w\xE4hlen.",
    "create.save": "Anlegen",
    "create.saving": "Wird angelegt\u2026",
    "create.contact": "Neuer Kontakt",
    "create.company": "Neue Firma",
    "create.lead": "Neuer Lead",
    "create.deal": "Neuer Deal",
    "create.fullName": "Vollst\xE4ndiger Name",
    "create.firstName": "Vorname",
    "create.lastName": "Nachname",
    "create.personTitle": "Titel",
    "create.email": "E-Mail",
    "create.phone": "Telefon",
    "create.linkedin": "LinkedIn",
    "create.linkedinUrl": "LinkedIn-URL",
    "create.candidateOrgKey": "Firmen-Schl\xFCssel (Kandidat)",
    "create.displayName": "Firmenname",
    "create.legalName": "Rechtlicher Name",
    "create.industry": "Branche",
    "create.sizeBand": "Unternehmensgr\xF6\xDFe",
    "create.addressLine1": "Stra\xDFe und Hausnummer",
    "create.addressLine2": "Adresszusatz",
    "create.city": "Stadt",
    "create.region": "Bundesland / Region",
    "create.postalCode": "PLZ",
    "create.country": "Land (ISO-3166, z. B. DE)",
    "create.domain": "Prim\xE4re Domain",
    "create.companyName": "Firma",
    "create.dealName": "Deal-Name",
    "create.amount": "Wert",
    "create.currency": "W\xE4hrung",
    "create.stage": "Phase",
    "create.organization": "Firma",
    "create.expectedClose": "Erwarteter Abschluss",
    "field.unset": "Nicht gesetzt",
    "field.addEmail": "E-Mail hinzuf\xFCgen",
    "field.addPhone": "Telefon hinzuf\xFCgen",
    "field.addDomain": "Domain hinzuf\xFCgen",
    "field.addLegalName": "Rechtlichen Namen hinzuf\xFCgen",
    "field.addIndustry": "Branche hinzuf\xFCgen",
    "field.addLinkedinUrl": "LinkedIn-URL hinzuf\xFCgen",
    "field.domain": "Domain",
    "field.domainRequired": "Eine Domain kann hier nicht gel\xF6scht werden \u2014 daf\xFCr den vollst\xE4ndigen Editor verwenden.",
    "field.emailType": "Typ",
    "field.emailWork": "Gesch\xE4ftlich",
    "field.emailPersonal": "Privat",
    "field.emailOther": "Sonstige",
    "field.phoneType": "Typ",
    "field.phoneWork": "Gesch\xE4ftlich",
    "field.phoneMobile": "Mobil",
    "field.phoneHome": "Privat",
    "field.phoneOther": "Sonstige",
    "field.primary": "Prim\xE4r",
    "field.removeRow": "Entfernen",
    "field.yes": "Ja",
    "field.no": "Nein",
    "dedupe.viewExisting": "Vorhandenen Eintrag anzeigen",
    "today.title": "Heute bei diesem Account",
    "today.loading": "Account wird gelesen\u2026",
    "today.failed": "Das lie\xDF sich nicht zusammenstellen. Der Rest der Seite zeigt weiterhin, was gelesen werden konnte.",
    "today.quiet": "Hier braucht Sie heute nichts.",
    "today.withheld": "F\xFCr Sie ausgeblendet: {sections}. Diese Liste ist ohne sie zusammengestellt.",
    "today.nature.fact": "Fakt",
    "today.nature.assessment": "Einsch\xE4tzung",
    "today.nature.recommendation": "Vorschlag",
    "today.source.nextSteps": "offene Aufgaben",
    "today.source.nextMeeting": "der Kalender",
    "today.source.deals": "Deals",
    "today.task.overdue": "War f\xE4llig {when}",
    "today.task.due": "F\xE4llig {when}",
    "today.task.undated": "Kein Datum gesetzt",
    "today.task.open": "Aufgabe \xF6ffnen",
    "today.meeting.headline": "{subject} \u2014 {when}",
    "today.meeting.withWhen": "Mit {who} \xB7 {when}",
    "today.meeting.prepare": "Termin vorbereiten",
    "today.source.people": "die Kontakte",
    "today.source.standing": "wer am Zug ist und die Signale",
    "today.source.activities": "was gesprochen wurde",
    "today.commitment.overdueAtLeast": "{count}+ \xFCberf\xE4llig",
    "today.commitment.openAtLeast": "{count}+ offen",
    "today.route.ofThoseShown": "von den gezeigten Kontakten",
    "today.tile.signal": "Gut zu wissen",
    "today.tile.commitment": "N\xE4chste Zusage",
    "today.tile.meeting": "N\xE4chster Termin",
    "today.tile.route": "Bester Weg hinein",
    "today.tile.lastInteraction": "Letzter echter Austausch",
    "today.tile.risk": "Risiko",
    "today.commitment.overdueCount": "{count} \xFCberf\xE4llig",
    "today.commitment.openCount": "{count} offen",
    "today.commitment.due": "F\xE4llig {when}",
    "today.commitment.overdue": "\xDCberf\xE4llig seit {when}",
    "today.commitment.undated": "Kein F\xE4lligkeitsdatum",
    "today.route.headline": "{colleague} \u2192 {contact}",
    "today.route.remainder": "{count} weitere Kolleginnen haben Kontakt gehabt",
    "today.draft.to": "Follow-up an {name} entwerfen",
    "today.draft.act": "Entwerfen",
    "evidence.confirm": "Best\xE4tigen",
    "evidence.correct": "Korrigieren",
    "evidence.save": "Speichern",
    "evidence.saving": "Wird gespeichert\u2026",
    "evidence.cancel": "Abbrechen",
    "evidence.correctedValue": "Korrigierter Wert",
    "evidence.confirmedAt": "Von einer Person best\xE4tigt {when}",
    "evidence.humanSet": "Von einer Person gesetzt",
    "co.routes.untried": "Noch nicht versucht \u2014 niemand hier hat geschrieben",
    "co.routes.more": "+{count} weitere",
    "acctCoverage.open": "Abdeckung vergleichen",
    "acctCoverage.title": "Wer diesen Account abdeckt",
    "acctCoverage.contact": "Kontakt",
    "acctCoverage.findContact": "Kontakt suchen",
    "acctCoverage.untried": "Nicht versucht",
    "acctCoverage.noMatch": "Kein Kontakt passt dazu.",
    "acctCoverage.columnCap": "{cap} Kolleginnen und Kollegen angezeigt \u2014 einen abw\xE4hlen, um einen weiteren hinzuzuf\xFCgen.",
    "acctCoverage.partial": "Dieses Raster stammt aus einem unvollst\xE4ndigen Lesevorgang. Eine leere Zelle kann also bedeuten, dass der Lesevorgang abgebrochen wurde \u2014 nicht, dass niemand es versucht hat.",
    "acctCoverage.noneButPartial": "Es wurde niemand mit Kontakt zur\xFCckgegeben, der Lesevorgang war aber begrenzt \u2014 das ist keine Aussage dar\xFCber, dass niemand diesen Account abdeckt.",
    "acctCoverage.noneAtAll": "Bisher hat hier niemand Nachrichten mit jemandem in dieser Firma ausgetauscht.",
    "docs.title": "Dokumente",
    "docs.empty": "Noch keine Dokumente zu diesem Account.",
    "docs.noneInCategory": "Keine Dokumente dieser Art zu diesem Account.",
    "docs.pinned": "Angeheftet",
    "docs.download": "Herunterladen",
    "docs.scanning": "Wird gepr\xFCft \u2014 noch nicht herunterladbar",
    "docs.blocked": "Vom Scanner blockiert",
    "docs.category.all": "Alle",
    "docs.category.contract": "Vertrag",
    "docs.category.offer": "Angebot",
    "docs.category.legal": "Recht",
    "docs.category.email": "E-Mail-Anhang",
    "docs.category.other": "Sonstiges",
    "docs.state.draft": "Entwurf",
    "docs.state.current": "Aktuell",
    "docs.state.final": "Final",
    "docs.state.superseded": "Ersetzt",
    "log.title": "Aktivit\xE4t erfassen",
    "log.addTask": "Aufgabe anlegen",
    "log.sub": "eine Notiz oder Aufgabe, direkt auf diese Timeline",
    "log.kind": "Art",
    "log.kindNote": "Notiz",
    "log.kindTask": "Aufgabe",
    "log.subject": "Betreff",
    "log.body": "Details",
    "log.dueAt": "F\xE4llig am",
    "log.save": "Erfassen",
    "log.saving": "Wird erfasst\u2026",
    "compose.reply": "Antworten",
    "compose.relink": "Neu verkn\xFCpfen",
    "compose.draftWithAi": "Mit KI entwerfen",
    "compose.drafting": "Wird entworfen\u2026",
    "compose.discardDraft": "Entwurf verwerfen",
    "compose.discardDraftHint": "Meldet Ihrer Voice DNA, dass dieser Entwurf danebenlag. Der erzeugte Text wird nie gespeichert.",
    "compose.aiDisclosureTitle": "KI-gest\xFCtzter Entwurf",
    "compose.aiDisclosureFallback": "Dieser Entwurf stammt von einer KI. Lesen und \xFCberarbeiten Sie ihn, bevor Sie senden.",
    "compose.voiceVersion": "Aus Ihrem Korpus gebaut \xB7 v{n}",
    "compose.provisional": "Vorl\xE4ufige Stimme",
    "compose.provisionalHint": "Ihre Voice DNA wird noch aufgebaut. Sie pr\xE4gt diesen Entwurf schon genauso wie eine fertige \u2014 es wird nichts zur\xFCckgehalten.",
    "compose.intent": 'Entwurf steuern (optional), z. B. "h\xF6fliche Nachfrage"',
    "compose.to": "An",
    "compose.cc": "Cc",
    "compose.subject": "Betreff",
    "compose.noGroundableRecipient": "Noch kein Kontakt zu diesem Account \u2014 schreibe die Nachricht selbst oder lege zuerst einen Kontakt an",
    "compose.draftTo": "Entwurf an",
    "compose.draftToUnset": "Kontakt w\xE4hlen",
    "compose.relatedTo": "Bezug",
    "compose.relatedToNone": "Der Account allgemein",
    "compose.basedOn": "Grundlage: {inputs}",
    "compose.whyThisDraft": "Warum dieser Entwurf?",
    "compose.body": "Nachricht",
    "compose.purpose": "Einwilligungszweck",
    "compose.purposeHint": "Der Versand ist nur erlaubt, wenn jeder Empf\xE4nger f\xFCr diesen Zweck eingewilligt hat.",
    "compose.send": "Senden",
    "compose.sendConfirmTitle": "Diese E-Mail senden?",
    "compose.sendBody": "Sie senden diese E-Mail jetzt. Dies ist eine ausgehende, unwiderrufliche Aktion.",
    "compose.sendMessageConfirmTitle": "Diese Nachricht senden?",
    "compose.sendMessageBody": "Sie senden diese Nachricht jetzt. Dies ist eine ausgehende, unwiderrufliche Aktion.",
    "compose.consentBlockedTitle": "Versand blockiert \u2014 keine Einwilligung",
    "compose.consentBlocked": "Ein Empf\xE4nger hat f\xFCr diesen Zweck nicht eingewilligt, daher wurde der Versand unterdr\xFCckt (Standard-Ablehnung).",
    "compose.consentGoto": "Einwilligung pr\xFCfen",
    "compose.draftUnavailable": "KI-Entwurf ist nicht verf\xFCgbar (das Modell ist nicht konfiguriert). Sie k\xF6nnen die E-Mail weiterhin selbst schreiben.",
    "compose.sendUnavailable": "Versand ist nicht verf\xFCgbar (kein Mailer konfiguriert).",
    "compose.mailboxNotSendCapable": "Ihr Postfach ist zum Erfassen verbunden, hat aber nie die Erlaubnis zum Senden erhalten. Verbinden Sie es neu und stimmen Sie dem Versand zu \u2014 ein Postfach, das vor der Versandfunktion verbunden wurde, l\xE4sst sich nicht nachtr\xE4glich erweitern.",
    "compose.mailboxNotSendCapableGoto": "Postfach neu verbinden",
    "compose.sharedUnsubscribeToken": "Eine Nachricht mit Abmeldelink erreicht immer nur eine Adresse, denn dieser Link ist der Einwilligungsnachweis genau dieses Empf\xE4ngers. Senden Sie sie einzeln, ohne Cc.",
    "compose.multiRecipientWarning": "Dieser Zweck f\xFChrt einen Abmeldelink mit sich; ein Versand an mehr als eine Adresse wird deshalb abgelehnt. Senden Sie einzeln, ohne Cc.",
    "compose.relinkTitle": "Diese Aktivit\xE4t neu verkn\xFCpfen",
    "compose.relinkTarget": "Person, Organisation, Deal oder Lead suchen",
    "compose.relinkReplace": "Verschieben statt zus\xE4tzlich verkn\xFCpfen",
    "compose.relinkReplaceHint": "Ersetzt die bestehende Verkn\xFCpfung desselben Typs, statt eine weitere hinzuzuf\xFCgen.",
    "compose.relinkConfirm": "Neu verkn\xFCpfen",
    "compose.emptyRecipients": "F\xFCgen Sie mindestens einen Empf\xE4nger hinzu.",
    "compose.removeRecipient": "{recipient} entfernen",
    "compose.actionFailed": "Die Anfrage ist fehlgeschlagen. Bitte erneut versuchen.",
    "tasks.overdue": "\xDCberf\xE4llig",
    "tasks.today": "Heute",
    "tasks.upcoming": "Demn\xE4chst",
    "tasks.undated": "Ohne Termin",
    "tasks.complete": "Erledigt",
    "tasks.snooze": "1 Tag sp\xE4ter",
    "tasks.detail": "Aufgabe",
    "tasks.isDone": "Abgeschlossen",
    "tasks.logged": "Erfasst",
    "tasks.new": "Neue Aufgabe",
    "tasks.subject": "Betreff",
    "tasks.dueDate": "F\xE4llig am",
    "tasks.remindAt": "Erinnere mich am",
    "tasks.remind": "Erinnere mich",
    "tasks.reminder": "Erinnerung",
    "tasks.setReminder": "Erinnerung setzen",
    "tasks.clearReminder": "Erinnerung entfernen",
    "reports.sub": "Deals je Phase \u2014 ungewichtet neben gewichtet",
    "reports.count": "Deals",
    "reports.unweighted": "Ungewichtet",
    "reports.weighted": "Gewichtet",
    "reports.planNote": "der ausgef\xFChrte Plan und die Zeilen, auf die sich die Zahl zur\xFCckrechnet",
    "reports.reportDeals": "Deals nach Phase",
    "reports.reportForecast": "Forecast",
    "reports.reportOpenByCompany": "Offene Deals pro Firma",
    "reports.forecastBanner": "Kategoriesummen sind ungewichtet; die gewichtete Zahl des Boards ist \u03A3(Betrag \xD7 Phasenwahrscheinlichkeit) \u2014 bewusst zwei verschiedene Zahlen.",
    "reports.company": "Firma",
    "reports.openDeals": "Offene Deals",
    "explain.sources": "Quellzeilen",
    "explain.definition": "Wie diese Zahl hergeleitet wird",
    "ai.sub": "bring deinen eigenen Agenten mit \u2014 geregelt \xFCber die zwei Stufen",
    "ai.fromPalette": "Aus der Palette",
    "ai.tiers": "Was ein Agent darf",
    "ai.tierAutoExecute": "Lesen & Entwerfen l\xE4uft sofort.",
    "ai.tierAutoExecuteDetail": "Nachschlagen, Zusammenfassen, Entw\xFCrfe \u2014 sichtbar, umkehrbar, protokolliert.",
    "ai.tierConfirmationRequired": "Schreiben & Senden wartet auf dich.",
    "ai.tierConfirmationRequiredDetail": "Externe Sendungen und Daten\xE4nderungen landen zuerst im Eingang.",
    "ai.connect": "Agent verbinden",
    "ai.connectDetail": "Erstell in den Einstellungen einen Passport und h\xE4ng einen MCP-f\xE4higen Agenten an deinen Workspace. Er liest nur, was du sehen kannst.",
    "ai.paletteHint": "Frag von \xFCberall mit",
    "settings.identity": "Du",
    "settings.preferences": "Voreinstellungen",
    "settings.preferencesSub": "Design und Sprache, f\xFCr diesen Browser.",
    "role.admin": "Admin",
    "role.manager": "Manager",
    "role.rep": "Vertrieb",
    "role.readOnly": "Nur Lesen",
    "role.ops": "Ops",
    "inlineChoice.change": "{field} \xE4ndern",
    "inlineText.save": "Speichern",
    "inlineText.cancel": "Abbrechen",
    "rbac.masked": "Verborgener Wert",
    "settings.saved": "Gespeichert.",
    "settings.passports": "Agenten-Passports",
    "settings.passportsSub": "ein Agent handelt als du, nie \xFCber dir \u2014 jeder Aufruf pr\xFCft deine Rechte neu",
    "passport.select": "Passport",
    "passport.noneOption": "Kein Passport",
    "settings.passportsLendHint": "Diese kannst du verleihen. Verbindet sich ein MCP-Client, fragt er, welchen du \xFCbergibst \u2014 die Verbindung tr\xE4gt danach genau die Scopes dieses Passports.",
    "settings.passportLabel": "Agentenname",
    "settings.mint": "Passport ausstellen",
    "agents.connected": "Verbundene Agenten",
    "agents.connectedSub": "MCP-Clients mit eigenem Credential, abgeleitet aus einem Passport, den du verliehen hast",
    "agents.noneConnected": "Noch ist kein Agent verbunden.",
    "agents.connectedOn": "verbunden {date}",
    "agents.lentFrom": "verliehen aus \u201E{label}\u201C",
    "agents.disconnect": "Trennen",
    "agents.disconnectNamed": "{client} trennen",
    "agents.disconnected": "getrennt",
    "agents.lapsed": "Credential abgelaufen",
    "agents.renewing": "wird erneuert",
    "agents.renewsBy": "Credential erneuert bis {date}",
    "agents.expiredOn": "Credential abgelaufen {date}",
    "agents.revokeGrant": "Verbindung beenden",
    "agents.revokeGrantNamed": "Verbindung zu {client} beenden",
    "agents.disconnectConfirm": "Das beendet die ganze Verbindung, nicht nur ein Credential: der Agent verliert den Zugriff beim n\xE4chsten Aufruf und kann nicht erneuern. F\xFCr eine neue Verbindung verleihst du wieder einen Passport.",
    "agents.connectHow": "Agent verbinden",
    "agents.connectSteps": "Stelle oben einen Passport aus und f\xFChre dann einen dieser Befehle aus. Der Client registriert sich selbst und bringt dich hierher zur\xFCck, um zu w\xE4hlen, welchen Passport du verleihst.",
    "agents.connectAntigravityPath": "Antigravity hat keinen Add-Befehl \u2014 trage den Block in ~/.gemini/config/mcp_config.json ein.",
    "agents.connectorOff": "Der MCP-Connector ist f\xFCr diese Installation aus.",
    "agents.connectorOffDetail": "Bis ein Betreiber ihn einschaltet, kann sich kein Agent verbinden. Deine Passports funktionieren weiterhin als REST-Credentials.",
    "settings.tokenOnce": "Jetzt kopieren \u2014 dieses Token siehst du nur einmal.",
    "settings.token": "Token",
    "settings.autonomy": "Autonomie-Stufen",
    "settings.autonomySub": "was sofort l\xE4uft und was im Eingang wartet",
    "settings.tierRead": "Lesen, Zusammenfassen, Entwerfen \u2014 l\xE4uft sofort, voll protokolliert.",
    "settings.tierSend": "E-Mail senden, Termine buchen, Daten \xE4ndern \u2014 wartet auf deine Freigabe.",
    "settings.tierAdvance": "Deal-Phase weiterschieben \u2014 immer erst best\xE4tigen.",
    "settings.locked": "gesperrt",
    "settings.purposes": "Einwilligungszwecke",
    "settings.created": "erstellt {date}",
    "settings.expires": "l\xE4uft ab {date}",
    "settings.revoked": "widerrufen",
    "settings.revoke": "Widerrufen",
    "settings.revokeConfirm": "Das Credential dieses Passports wird sofort ung\xFCltig \u2014 der Agent verliert beim n\xE4chsten Aufruf den Zugriff.",
    "settings.automations": "Automatisierungen",
    "settings.automationsSub": "der geschlossene Starter-Katalog \u2014 aktivieren, parametrisieren, pausieren",
    "settings.openAutomations": "Automatisierungs-Editor \xF6ffnen",
    "settings.dangerZone": "Gefahrenzone",
    "settings.dangerZoneSub": "nur nicht-produktiv \u2014 auf dieser Installation nicht r\xFCckg\xE4ngig zu machen",
    "settings.resetDataDesc": "Setzt diese Installation auf den Zustand nach der Ersteinrichtung zur\xFCck. Fach- und Workspace-Konfigurationsdaten werden gel\xF6scht; die Organisation und ihre Nutzer bleiben erhalten und angemeldet.",
    "settings.resetDataButton": "Daten zur\xFCcksetzen\u2026",
    "settings.resetDataConfirmTitle": "Alle Daten zur\xFCcksetzen?",
    "settings.resetDataConfirmBody": "Gib zur Best\xE4tigung den Namen deiner Organisation ein. Dies kann nicht r\xFCckg\xE4ngig gemacht werden.",
    "settings.resetDataConfirmName": "Gib diesen Organisationsnamen ein:",
    "settings.resetDataConfirmLabel": "Organisationsname best\xE4tigen",
    "settings.resetDataResult": "{tables} Tabellen, {jobs} Job-Eintr\xE4ge, {streams} Event-Streams, {keys} Cache-Schl\xFCssel und {objects} gespeicherte Dateien gel\xF6scht.",
    "settings.resetDataDrainWarning": "Beim Start des Zur\xFCcksetzens lief noch ein Hintergrund-Job. Er schl\xE4gt gegen die gel\xF6schten Daten fehl \u2014 unkritisch, aber es erscheint ein Fehler im Log.",
    "settings.audit": "Audit-Log",
    "audit.you": "Du",
    "audit.teammate": "Ein Teammitglied",
    "audit.system": "System",
    "audit.onBehalfOfYou": "in deinem Auftrag",
    "audit.onBehalfOfTeammate": "im Auftrag eines Teammitglieds",
    "settings.auditSub": "jede Aktion, zugeordnet \u2014 Mensch, Agent oder Connector",
    "settings.auditFilters": "Filter",
    "settings.auditEntries": "Eintr\xE4ge",
    "settings.auditActor": "Akteur",
    "settings.auditEntity": "Entit\xE4tstyp",
    "settings.auditEntityId": "Entit\xE4ts-ID",
    "settings.auditAction": "Aktion",
    "settings.auditFrom": "Von",
    "settings.auditTo": "Bis",
    "settings.auditExpand": "\xC4nderungsdetail anzeigen",
    "settings.auditRule": "Berechtigungsregel",
    "settings.auditOnBehalf": "im Auftrag von",
    "settings.privacy": "Datenschutz-Eingang",
    "settings.privacySub": "Betroffenenanfragen mit ihren gesetzlichen Fristen",
    "settings.due": "f\xE4llig {date}",
    "privacy.addPurpose": "Zweck hinzuf\xFCgen",
    "privacy.purposeKey": "Schl\xFCssel",
    "privacy.purposeLabel": "Bezeichnung",
    "privacy.purposeDoi": "Erfordert Double-Opt-in",
    "privacy.purposeCreate": "Zweck anlegen",
    "privacy.purposeAppendOnly": "Ein Zweck kann nach dem Anlegen nicht umbenannt oder entfernt werden \u2014 der Katalog ist append-only. W\xE4hle den Schl\xFCssel sorgf\xE4ltig.",
    "privacy.facetAll": "Alle",
    "privacy.overdue": "\xDCberf\xE4llig",
    "privacy.closed": "Abgeschlossen \u2014 eine abgeschlossene Anfrage wird nie wieder ge\xF6ffnet. Ein neues Anliegen ist eine neue Anfrage.",
    "privacy.assignee": "Zust\xE4ndig",
    "privacy.assigneeUnassignable": "Einmal gesetzt, kann die Zust\xE4ndigkeit hier nicht entfernt werden.",
    "privacy.resolution": "Ergebnis",
    "privacy.resolutionRequired": "Zum Abschlie\xDFen einer Anfrage braucht es ihre Antwort.",
    "privacy.movedOn": "Diese Anfrage ist weitergezogen \u2014 jemand anders hat zuerst entschieden. Bitte unten neu lesen.",
    "privacy.inProgress": "In Bearbeitung",
    "privacy.fulfil": "Erf\xFCllen",
    "privacy.reject": "Ablehnen",
    "privacy.newRequest": "Neuer Antrag",
    "privacy.kind": "Art",
    "privacy.person": "Person",
    "privacy.subjectRef": "Betroffenen-Referenz",
    "privacy.dueAt": "Frist",
    "privacy.openRequest": "Antrag anlegen",
    "privacy.erasureNeedsPerson": "Ein L\xF6schantrag muss eine Person in diesem Workspace benennen \u2014 bei Erf\xFCllung wird genau dieser Datensatz gel\xF6scht. Eine Freitext-Referenz kann nicht gel\xF6scht werden.",
    "privacy.accessManual": "Ein Auskunftsantrag wird von Hand erf\xFCllt: Halte im Ergebnis fest, was du versendet hast. Dieses System stellt die Daten nicht automatisch zusammen und exportiert sie nicht f\xFCr dich.",
    "privacy.fulfilErasureTitle": "L\xF6schantrag erf\xFCllen",
    "privacy.erasureIrreversible": "Dies l\xF6scht die Person dauerhaft im gesamten System \u2014 Datensatz, erfasste Aktivit\xE4t und abgeleitete Werte. Das kann nicht r\xFCckg\xE4ngig gemacht werden. Die L\xF6schung selbst wird protokolliert.",
    "privacy.typeErase": "Zum Best\xE4tigen ERASE eingeben",
    "privacy.erasureConfirm": "L\xF6schen + sperren",
    "privacy.legalHold": "Blockiert \u2014 gesetzliche Aufbewahrungspflicht. Diese Person befindet sich innerhalb einer gesetzlichen Aufbewahrungsfrist, daher setzt sich die L\xF6schung hier nicht durch (Art. 17 Abs. 3 lit. b). Die Sperre gilt f\xFCr jede Rolle, einschlie\xDFlich Admin \u2014 es gibt kein Umgehen davon. Der Versuch wurde protokolliert.",
    "settings.pipelines": "Pipelines",
    "settings.pipelinesSub": "Pipelines und ihre Phasen konfigurieren.",
    "pipeline.new": "Neue Pipeline",
    "pipeline.edit": "Pipeline bearbeiten",
    "pipeline.name": "Name",
    "pipeline.default": "Standard",
    "pipeline.notDefault": "Kein Standard",
    "pipeline.position": "Position",
    "stage.new": "Neue Phase",
    "stage.edit": "Phase bearbeiten",
    "stage.name": "Name",
    "stage.semantic": "Semantik",
    "stage.winProb": "Gewinnwahrscheinlichkeit",
    "stage.semOpen": "Offen",
    "stage.semWon": "Gewonnen",
    "stage.semLost": "Verloren",
    "ob.read": "Einlesen",
    "ob.confirm": "Best\xE4tigen",
    "ob.url": "Website",
    "ob.urlScheme": "https://",
    "ob.back": "Zur\xFCck",
    "ob.finish": "In den Workspace",
    "ob.restoring": "Deine Einrichtung wird wiederhergestellt\u2026",
    "ob.readKick": "Schritt 1 von 4 \xB7 Firmenkontext",
    "ob.readTitle": "Dein Unternehmen",
    "ob.readSub": "Von deiner Website lesen, oder selbst eintragen.",
    "ob.readChoice": "W\xE4hle, wie du deine Firma beschreiben m\xF6chtest",
    "ob.readWebsite": "Meine Website einlesen",
    "ob.readWebsiteSub": "Ich recherchiere; du best\xE4tigst jedes Detail.",
    "ob.readManual": "Erz\xE4hl es mir selbst",
    "ob.readManualSub": "Ich frage dich Schritt f\xFCr Schritt.",
    "ob.readTrustTitle": "Ich lese nur \xF6ffentliche Seiten. ",
    "ob.readTrustBody": "Ich speichere nichts, bevor du es best\xE4tigst.",
    "ob.coreIntroTitle": "Zuerst muss ich dein rechtliches Unternehmen kennen.",
    "ob.coreIntroBody": "Ich brauche Firmenname, Anschrift und USt- oder Registernummer. Dann lerne ich, was ihr verkauft und an wen.",
    "ob.coreLegalKicker": "Ich beginne mit der rechtlichen Identit\xE4t",
    "ob.corePathLabel": "Was ich lerne",
    "ob.corePathLegal": "Rechtliche Identit\xE4t",
    "ob.corePathOffer": "Angebot",
    "ob.corePathCustomer": "Kunden",
    "ob.coreReadingPage": "Ich lese gerade",
    "ob.coreWebsiteTitle": "Welche Website soll ich lesen?",
    "ob.coreWebsiteBody": "Ich lese zuerst das Impressum, dann Produkte, Kunden und Positionierung.",
    "ob.corePreparing": "Ich bereite das Einlesen von {host} vor",
    "ob.coreLegalReading": "Ich lese die rechtliche Identit\xE4t auf {host}",
    "ob.coreLegalReadingBody": "Ich suche Impressum, Anschrift und Register- oder USt-Nummer. Ungenanntes bleibt leer.",
    "ob.coreBusinessReading": "Ich lerne, wie das Gesch\xE4ft funktioniert",
    "ob.coreBusinessReadingBody": "Ich verbinde Produkte, Kunden und Positionierung mit dem genauen \xF6ffentlichen Text, der sie belegt.",
    "ob.coreReady": "Ich habe {count} belegte Firmendaten gefunden",
    "ob.corePartial": "Ich habe {count} n\xFCtzliche Angaben gefunden \u2014 mit L\xFCcken",
    "ob.coreReadyBody": "Noch nichts gespeichert. Pr\xFCf zuerst die rechtliche Identit\xE4t, dann das Angebot.",
    "ob.coreDeferredBody": "Ich setze das Einlesen automatisch fort.",
    "ob.coreFailedBody": "Ich konnte diese Website nicht sicher lesen und habe gestoppt statt zu raten. Sag es mir selbst.",
    "ob.coreFindingsTitle": "Was ich gefunden habe und belegen kann",
    "ob.coreFindingsBody": "Zu jedem Wert geh\xF6rt der \xF6ffentliche Wortlaut. Unbelegtes lasse ich leer.",
    "ob.ai.identity": "Hallo, ich bin Margince",
    "ob.ai.role": "Deine KI f\xFCr Firmenrecherche",
    "ob.ai.speaker": "M",
    "ob.ai.speakerName": "Margince",
    "ob.ai.ready": "Ich bin bereit f\xFCr die Recherche",
    "ob.ai.configured": "Konfigurierte KI",
    "ob.ai.modelsUsed": "In dieser Aufgabe verwendete Modelle",
    "ob.ai.route": "Aufgabe \xB7 Stufe \xB7 Provider",
    "ob.ai.calls": "KI-Aufrufe",
    "ob.ai.tokens": "Tokens",
    "ob.ai.latency": "Modell-Latenz",
    "ob.ai.estimatedCost": "Gesch\xE4tzte Provider-Kosten",
    "ob.ai.partialEstimate": "Teilbetrag \xB7 nicht bepreiste Nutzung vorhanden",
    "ob.ai.awaitingModel": "Nach meinem ersten Modellaufruf sichtbar",
    "ob.ai.notAvailableYet": "Noch nicht verf\xFCgbar",
    "ob.ai.runtimeUnavailable": "Laufzeitdetails nicht verf\xFCgbar",
    // Die Laufzeit-Offenlegung ist ein Chip zum Öffnen, kein Dauerband: Kosten
    // stehen da, WÄHREND sie entstehen, aber wer entscheidet, ob eine
    // Rechtsform stimmt, soll dafür keine Abrechnungstabelle lesen müssen.
    "ob.ai.runtimeChip": "Was antwortet, und was es kostet",
    "ob.ai.answeringNow": "Was gerade antwortet",
    "ob.ai.runScope": "Nur dieser Lauf. Das ganze Protokoll: Einstellungen \u2192 KI.",
    "ob.ai.tier.localSmall": "lokal, schnell",
    "ob.ai.tier.cheapCloud": "Cloud, effizient",
    "ob.ai.tier.premium": "Premium-Reasoning",
    "ob.ai.tier.frontier": "Frontier-Reasoning",
    "ob.ai.tier.localLarge": "lokal, erweitert",
    // Die Klartext-Zeile im Rail-Footer: Die genauen IDs sind einen Klick
    // entfernt in der Zeile „Konfigurierte KI“ des Laufzeit-Chips — hier steht
    // nur, was auf den ersten Blick zählt: wie viele Modelle, und wo sie laufen.
    "ob.ai.summary.cloud.one": "1 Modell, l\xE4uft in der Cloud",
    "ob.ai.summary.cloud.other": "{count} Modelle, laufen in der Cloud",
    "ob.ai.summary.local.one": "1 Modell, l\xE4uft lokal",
    "ob.ai.summary.local.other": "{count} Modelle, laufen lokal",
    "ob.ai.summary.hybrid.one": "1 Modell, teils Cloud, teils lokal",
    "ob.ai.summary.hybrid.other": "{count} Modelle, teils Cloud, teils lokal",
    "ob.ai.summary.development.one": "1 Modell, Entwicklungsmodus",
    "ob.ai.summary.development.other": "{count} Modelle, Entwicklungsmodus",
    "ob.ai.summary.none": "Noch kein Modell konfiguriert",
    "ob.ai.summaryProviders.one": "1 Provider konfiguriert",
    "ob.ai.summaryProviders.other": "{count} Provider konfiguriert",
    "ob.ai.readFirst": "Starte zuerst die Firmeneinrichtung.",
    "ob.ai.liveArtifact": "Lebendes, pr\xFCfbares Ergebnis",
    "ob.ai.companyKnowledge": "Was ich \xFCber dein Unternehmen verstehe",
    "ob.ai.companyKnowledgeBody": "Website-Belege bleiben von unserem Gespr\xE4ch getrennt. Du entscheidest, was Firmenkontext wird.",
    "ob.ai.companyKnowledgeManualBody": "Deine Antworten und meine Vorschl\xE4ge bleiben hier bearbeitbar. Du entscheidest, was Firmenkontext wird.",
    "ob.ai.askPlaceholder": "Frag mich zu einem Fund, korrigiere ein Detail oder sag mir, was fehlt\u2026",
    "ob.ai.send": "An Margince senden",
    "ob.ai.reviewBoundary": "Ich kann hier \xC4nderungen vorschlagen. Ich \xFCbernehme sie erst nach deiner Freigabe in den Entwurf.",
    "ob.ai.confirmBoundary": "Nichts wird Firmenkontext, bevor du diesen Entwurf best\xE4tigst.",
    "ob.ai.confirmCompany": "Firma best\xE4tigen und speichern",
    "ob.ai.thinking": "Ich pr\xFCfe das Dossier und bereite eine Antwort vor\u2026",
    "ob.ai.suggestedChanges": "Vorgeschlagene \xC4nderungen am Entwurf",
    "ob.ai.applyChanges": "In meinen Entwurf \xFCbernehmen",
    "ob.ai.applied": "In Entwurf \xFCbernommen",
    "ob.ai.finding": "belegter Fund",
    "ob.ai.findings": "belegte Funde",
    "ob.continueManual": "Erz\xE4hl es mir stattdessen",
    "ob.reviewFindings": "Meine Ergebnisse pr\xFCfen",
    "ob.live": "Live",
    "ob.readingHost": "Ich erschlie\xDFe {host}",
    "ob.readStatus.queued": "Ich bereite mich vor",
    "ob.readStatus.deferred": "Ich warte auf KI-Budget",
    "ob.readStatus.reading": "Ich lese gerade",
    "ob.readStatus.ready": "Ich bin mit dem Lesen fertig",
    "ob.readStatus.partial": "Ich bin fertig \u2014 mit einigen L\xFCcken",
    "ob.readStatus.failed": "Ich brauche deine Hilfe",
    "ob.readStatus.confirmed": "Ich habe deine Auswahl gespeichert",
    "ob.readStatus.abandoned": "Ich habe aufgeh\xF6rt",
    "ob.phaseDiscover": "Ich entdecke Seiten",
    "ob.phaseExtract": "Ich extrahiere belegte Fakten",
    "ob.phaseReady": "Ich bereite deine Pr\xFCfung vor",
    "ob.pagesRead": "Seiten, die ich gelesen habe",
    "ob.legalEntitiesFound": "rechtliche Einheiten, die ich gefunden habe",
    "ob.profileFindings": "Profildetails, die ich gefunden habe",
    "ob.usefulFacts": "weitere Fakten, die ich gefunden habe",
    "ob.coverageDetails": "Was ich abgedeckt und nicht lesen konnte",
    "ob.legalFoundTitle": "Rechtliche Einheiten, die ich gefunden habe",
    "ob.legalFoundBody": "Jeder Block beh\xE4lt Name, Anschrift und Register- oder USt-Nummer. Deine w\xE4hlst du in der Pr\xFCfung.",
    "ob.legalEntity": "Rechtliche Einheit",
    "ob.confirmWebsite": "Ich habe diese Angaben mit {count} \xF6ffentlichen Seiten belegt. \xC4nderungen werden deine Aussage; unver\xE4nderte Werte behalten ihre Belege.",
    "ob.confirmManual": "Du hast mir diese Angaben direkt gegeben, deshalb speichere ich sie als menschliche Aussagen.",
    "ob.legalTitle": "Welche rechtliche Einheit soll ich verwenden?",
    "ob.legalSub": "Ich habe mehrere Einheiten im Impressum gefunden. W\xE4hle deine und ich trage ihre Daten ein.",
    "ob.factsTitle": "Weitere Fakten, die ich gefunden habe",
    "ob.factsSelected": "{selected} von {total} ausgew\xE4hlt",
    "ob.factsSub": "W\xE4hle ab, was nicht Teil des Firmenkontexts werden soll \u2014 bis zu 100 Angaben k\xF6nnen ausgew\xE4hlt sein.",
    "ob.nowUnderstands": "Ich verstehe jetzt",
    "ob.contextReady": "Ich nutze diesen Kontext f\xFCr Entw\xFCrfe, Suche, Agenten und Voice DNA \u2014 mit Herkunft.",
    "ob.s1.kick": "Schritt 2 von 5 \xB7 best\xE4tigen",
    "ob.s1.title": "Pr\xFCfe, was ich \xFCber dein Unternehmen gelernt habe",
    "ob.s1.sub": "Ich habe nur ausgef\xFCllt, was ich auf deiner Website belegen konnte. Bitte korrigiere, was nicht stimmt.",
    "ob.s1.urlPlaceholder": "deinefirma.de",
    "ob.s1.identityLabel": "Rechtliche Organisation",
    "ob.s1.offerLabel": "Produkte und Angebot",
    "ob.s1.customerLabel": "Kunde",
    "ob.s1.salesLabel": "Positionierung und Vertriebskontext",
    "ob.s1.fieldRequired": "Pflichtfeld.",
    "ob.s1.requiredMissing": "Diese Felder fehlen noch: {fields}",
    "ob.s1.saving": "Wird gespeichert\u2026",
    "ob.s1.saveFailed": "Deine Firma konnte nicht gespeichert werden",
    "ob.s1.savedNote": "In deinem Workspace gespeichert. \xC4ndere hier etwas und geh weiter \u2014 dann wird erneut gespeichert.",
    "ob.s1.omitLabel": "Ich habe nichts erfunden",
    "ob.s1.omitBody": "Ich habe nur gef\xFCllt, was ich von deiner Seite zitieren kann. Was ich nicht belegen konnte, kannst du erg\xE4nzen.",
    "ob.readGo": "Meine Website einlesen",
    "ob.trustPublic": "Ich lese nur deine \xF6ffentliche Website. Kein Login n\xF6tig.",
    "ob.urlWillRead": "Ich lese {host}",
    "ob.readFromSite": "von der Website gelesen",
    "ob.failTitle": "Ich konnte von dieser Website nicht genug lesen",
    "ob.tryAnother": "Andere URL versuchen",
    "ob.manualChapterLegal": "Deine rechtliche Organisation",
    "ob.manualChapterOffer": "Produkte und Angebot",
    "ob.manualChapterCustomer": "Idealkunde",
    "ob.manualChapterSales": "Wie du verkaufst",
    "ob.manualNext": "N\xE4chste Frage",
    "ob.manualLater": "Sp\xE4ter erg\xE4nzen",
    "ob.manualReview": "Antworten pr\xFCfen",
    "ob.manualRequired": "Erforderlich f\xFCr ein nutzbares Firmenprofil",
    "ob.manualOptional": "Optional \u2014 leer lassen und sp\xE4ter erg\xE4nzen",
    "ob.manual.display_name": "Unter welchem Namen kennen Kunden dein Unternehmen?",
    "ob.manual.display_nameHint": "Nutze den vertrauten Firmen- oder Markennamen, der in Margince erscheinen soll.",
    "ob.manual.legal_name": "Wie lautet der vollst\xE4ndige eingetragene Firmenname?",
    "ob.manual.legal_nameHint": "Inklusive Rechtsform wie GmbH, AG, Ltd oder Inc. Erg\xE4nze ihn sp\xE4ter, wenn das nicht zutrifft.",
    "ob.manual.registered_address": "Wie lautet die eingetragene Anschrift?",
    "ob.manual.registered_addressHint": "Nutze die offizielle Anschrift aus Handelsregister oder Impressum.",
    "ob.manual.register_vat": "Wie lauten Register- und USt-IdNr./UID?",
    "ob.manual.register_vatHint": "Trage die Kennungen exakt wie ausgegeben ein. Leer lassen, wenn keine zutrifft.",
    "ob.manual.industry": "In welcher Branche ist das Unternehmen t\xE4tig?",
    "ob.manual.industryHint": "W\xE4hle die Beschreibung, die deine Kunden sofort verstehen w\xFCrden.",
    "ob.manual.history": "Welche Firmengeschichte sollte Margince kennen?",
    "ob.manual.historyHint": "Zum Beispiel Gr\xFCndungsjahr, Ursprung oder eine wichtige Ver\xE4nderung des Gesch\xE4fts.",
    "ob.manual.offer_summary": "Welche Produkte oder Leistungen verkauft ihr?",
    "ob.manual.offer_summaryHint": "Ein oder zwei konkrete S\xE4tze gen\xFCgen. Diese Erkl\xE4rung nutzt Margince f\xFCr euer Gesch\xE4ft.",
    "ob.manual.value_proposition": "Welches Ergebnis schafft das Angebot?",
    "ob.manual.value_propositionHint": "Erkl\xE4re den Kundennutzen, nicht nur die Produktfunktionen.",
    "ob.manual.usp": "Warum entscheiden sich Kunden f\xFCr euch?",
    "ob.manual.uspHint": "Nenne den wichtigsten echten Unterschied zu den Alternativen.",
    "ob.manual.icp": "Wer ist euer Idealkunde?",
    "ob.manual.icpHint": "Beschreibe Unternehmen oder Personen mit dem gr\xF6\xDFten Nutzen \u2014 Gr\xF6\xDFe, Branche, Situation oder Region.",
    "ob.manual.buying_center": "Wer pr\xFCft, kauft oder genehmigt den Kauf?",
    "ob.manual.buying_centerHint": "Nenne die typischen Rollen und wer am Ende entscheidet.",
    "ob.manual.customer_pains": "Mit welchen Problemen kommen diese Kunden zu euch?",
    "ob.manual.customer_painsHint": "Nutze die Probleme, wie Kunden sie selbst beschreiben w\xFCrden.",
    "ob.manual.desired_outcomes": "Was m\xF6chten sie erreichen?",
    "ob.manual.desired_outcomesHint": "Beschreibe die praktischen oder gesch\xE4ftlichen Ergebnisse, die ihnen wichtig sind.",
    "ob.manual.buying_intents": "Was signalisiert \xFCblicherweise Kaufinteresse?",
    "ob.manual.buying_intentsHint": "Zum Beispiel eine neue Initiative, Einstellungen, eine Frist oder ein operatives Problem.",
    "ob.manual.common_objections": "Welche Einw\xE4nde h\xF6rt ihr am h\xE4ufigsten?",
    "ob.manual.common_objectionsHint": "Nenne Bedenken, die einen Kauf regelm\xE4\xDFig verz\xF6gern oder verhindern.",
    "ob.manual.sales_motion": "Wie l\xE4uft ein typischer Verkauf ab?",
    "ob.manual.sales_motionHint": "Beschreibe den Weg vom ersten Gespr\xE4ch zur Entscheidung, einschlie\xDFlich Test oder Einkauf, wenn relevant.",
    "ob.field.display_name": "Firmenname",
    "ob.field.offer_summary": "Was verkaufst du?",
    "ob.field.icp": "Idealkunde",
    "ob.field.buying_center": "Wer kauft",
    "ob.field.value_proposition": "Nutzenversprechen",
    "ob.field.usp": "Was dich unterscheidet",
    "ob.field.customer_pains": "Kundenprobleme",
    "ob.field.desired_outcomes": "Gew\xFCnschte Ergebnisse",
    "ob.field.buying_intents": "Kaufanl\xE4sse",
    "ob.field.common_objections": "H\xE4ufige Einw\xE4nde",
    "ob.field.sales_motion": "Vertriebsmodell",
    "ob.field.legal_name": "Eingetragener Firmenname",
    "ob.field.registered_address": "Anschrift",
    "ob.field.register_vat": "Register / USt-ID",
    "ob.field.industry": "Branche",
    "ob.field.history": "Firmengeschichte",
    "ob.s3.title": "Sieh, was du gebaut hast \u2014",
    "ob.s3.titleEm": "ganz ohne Anbindung.",
    "ob.s3.sub": "Dein Workspace kennt dein Gesch\xE4ft und deine Stimme. Verbinde dein Postfach, es f\xFCllt sich.",
    "ob.s3.subNoVoice": "Dein Workspace kennt dein Gesch\xE4ft. Verbinde dein Postfach, es f\xFCllt sich.",
    "ob.s3.cardProfile": "Gesch\xE4ftsprofil",
    "ob.s3.cardProfileBody": "Best\xE4tigt und auf deiner Firmenseite gespeichert. Gelesene Felder behalten ihre Quelle.",
    "ob.s3.cardProfileSkippedBody": "Gelesen, aber nicht gespeichert: du hast Best\xE4tigen \xFCbersprungen. Geh zur\xFCck und best\xE4tige.",
    "ob.s3.cardVoice": "Deine Schreibstimme",
    "ob.s3.cardVoiceBody": "Gebaut aus dem Korpus, den du uns gerade gegeben hast. Entw\xFCrfe klingen ab Tag eins nach dir.",
    "ob.s3.cardVoiceSkippedBody": "\xDCbersprungen \u2014 Entw\xFCrfe nutzen eine neutrale Stimme. Deine baust du in den Einstellungen.",
    "ob.s3.cardPipeline": "Vertriebs-Pipeline",
    "ob.s3.cardPipelineBody": "Die Standard-B2B-Vorlage mit 7 Stufen, auf deine Branche gestimmt. Leer, bis du verbindest.",
    "ob.s3.cardDraft": "Ein Beispiel-Entwurf, in deiner Stimme",
    "ob.s3.cardDraftExample": "Ein Beispiel-Entwurf",
    "ob.s3.cardDraftBody": "Sieh ihn unten.",
    "ob.s3.exampleTag": "Illustratives Beispiel \u2014 noch nicht aus deinen Daten geschrieben",
    "ob.s3.exampleProspect": "Nordwind Robotics",
    "ob.s3.draftSample": "Betreff: Kurze Frage zu eurer Montagelinie\n\nHallo {{name}} \u2014 gesehen, dass {company} diskrete Montage im gro\xDFen Stil f\xE4hrt. Wir bringen Teams wie euch in 6 Wochen eine laufende Roboterzelle, ohne eure bestehenden SPS rauszurei\xDFen. 15 Minuten wert? Beste Gr\xFC\xDFe, Lars",
    "ob.s3.originLabel": "Woher diese Pipeline kommt",
    "ob.s3.originBody": "Die Standard-B2B-Vorlage, aus dem Read auf deine Branche gestimmt. Leer, bis du verbindest. Du gibst frei, was ein Deal wird.",
    "ob.s3.stillNothing": "Noch immer nichts verbunden. Du bestimmst, wann sich das \xE4ndert.",
    "ob.s4.sub": "Das Hirn steht. Verbinde dein Postfach, und dein CRM f\xFCllt sich selbst \u2014 Menschen, Firmen und Deals werden automatisch erfasst, du tippst sie nie.",
    "ob.s4.provGoogle": "Google",
    "ob.s4.provMicrosoft": "Microsoft",
    "ob.s4.provImap": "Beliebiges Postfach (IMAP)",
    "ob.s4.microsoftBtn": "Zugriff auf mein Microsoft erlauben",
    "ob.s4.microsoftHint": "Nur-Lese-Zugriff auf E-Mails. Du kannst die Verbindung jederzeit in den Einstellungen trennen.",
    "ob.s4.microsoftUnverified": "Eventuell erscheint ein Hinweis \u201Enicht verifizierte App\u201C \u2014 das ist diese selbstgehostete Installation, kein Dritter.",
    "ob.s4.microsoftFailed": "Die Microsoft-Verbindung wurde nicht abgeschlossen.",
    "ob.s4.connectOkTitle": "Verbunden",
    "ob.s4.connectOkBody": "Dein Postfach ist verkn\xFCpft. Die Erfassung startet beim n\xE4chsten Sync.",
    "ob.s4.connectVerifying": "Verbindung wird best\xE4tigt\u2026",
    "ob.s4.connectLive": "Aktiv und erfassend",
    "ob.s4.connectConfirmFailed": "Die Verbindung konnte nicht best\xE4tigt werden.",
    "ob.s4.connectRetry": "\xD6ffne Einstellungen \u2192 Integrationen, um es erneut zu versuchen.",
    "ob.s4.connectDenied": "Du hast den Zugriff abgelehnt \u2014 es wurde nichts verbunden.",
    "ob.s4.googleBtn": "Zugriff auf mein Gmail erlauben",
    "ob.s4.soon": "Bald",
    "ob.s4.googleHint": "Liest deine Mails und sendet nur, was du freigibst. Du best\xE4tigst bei Google und kannst jederzeit trennen.",
    "ob.s4.googleUnverified": "Zeigt Google \u201Enicht verifizierte App\u201C, w\xE4hl Erweitert \u2192 Fortfahren. Ohne deine Freigabe geht nichts raus.",
    "ob.s4.googleOkTitle": "Gmail verbunden",
    "ob.s4.googleOkBody": "Die Erfassung l\xE4uft im Hintergrund \u2014 neue Mails erscheinen innerhalb von etwa einer Minute auf deiner Timeline und bleiben ab jetzt von selbst synchron.",
    "ob.s4.googleLive": "Verbindung best\xE4tigt \u2014 Hintergrund-Erfassung l\xE4uft",
    "dedupe.title": "M\xF6gliche Duplikate",
    "dedupe.intro": "Paare, die die Erfassung als vermutlich dieselbe Person oder Firma erkannt hat. Zusammenf\xFChren erh\xE4lt die Historie beider Datens\xE4tze; Verwerfen bedeutet: nie wieder nach diesem Paar fragen.",
    "dedupe.loading": "Pr\xFCf-Warteschlange wird geladen\u2026",
    "dedupe.empty": "Keine Duplikate offen \u2014 die Warteschlange ist leer.",
    "dedupe.confidence": "\xDCbereinstimmung:",
    "dedupe.field": "Feld",
    "dedupe.left": "Links behalten",
    "dedupe.right": "Rechts behalten",
    "dedupe.kindPerson": "Person",
    "dedupe.kindOrganization": "Firma",
    "dedupe.mergeCta": "In Auswahl zusammenf\xFChren",
    "dedupe.notDuplicateCta": "Kein Duplikat",
    "dedupe.decided": "Entscheidung gespeichert.",
    "dedupe.undoCta": "R\xFCckg\xE4ngig",
    "dedupe.undone": "Paar wieder ge\xF6ffnet.",
    "dedupe.dismissNote": "Ausblenden",
    "backfill.title": "E-Mail-Verlauf importieren",
    "backfill.intro": "W\xE4hlen Sie, wie weit zur\xFCck importiert wird. Umfang und gesch\xE4tzte Kosten sehen Sie vor dem Start \u2014 Sie k\xF6nnen diesen Schritt auch \xFCberspringen.",
    "backfill.windowLabel": "Import-Zeitraum",
    "backfill.window3m": "3 Monate",
    "backfill.window6m": "6 Monate",
    "backfill.window12m": "12 Monate",
    "backfill.previewCta": "Erst den Umfang zeigen",
    "backfill.previewLoading": "Postfach wird gez\xE4hlt\u2026",
    "backfill.estimateMessages": "Nachrichten in diesem Zeitraum:",
    "backfill.estimateCost": "Gesch\xE4tzte KI-Kosten:",
    "backfill.estimateNote": "Eine Sch\xE4tzung, keine Rechnung \u2014 der tats\xE4chliche Verbrauch wird laufend gemessen und angezeigt.",
    "backfill.startCta": "Import starten",
    "backfill.starting": "Wird gestartet\u2026",
    "backfill.skip": "Verlaufs-Import \xFCberspringen",
    "backfill.skippedNote": "Kein Verlauf importiert. Neue Mails werden ab jetzt trotzdem erfasst \u2014 der Import l\xE4sst sich sp\xE4ter in den Einstellungen starten.",
    "backfill.loading": "Import-Status wird gepr\xFCft\u2026",
    "backfill.statusUnavailable": "Der Import-Status ist gerade nicht lesbar \u2014 die Erfassung selbst l\xE4uft weiter.",
    "backfill.queuedTitle": "Import eingereiht",
    "backfill.runningTitle": "E-Mail-Verlauf wird importiert",
    "backfill.doneTitle": "Verlaufs-Import abgeschlossen",
    "backfill.errorTitle": "Der Import hat ein Problem",
    "backfill.cancelledTitle": "Import abgebrochen",
    "backfill.progressLabel": "Import-Fortschritt",
    "backfill.countScanned": "Nachrichten durchsucht",
    "backfill.countCaptured": "Erfasst",
    "backfill.statEmails": "E-Mails erfasst",
    "backfill.statPeople": "Personen",
    "backfill.statCompanies": "Firmen zu pr\xFCfen",
    "backfill.errorNote": "Er versucht es selbstst\xE4ndig erneut; alles bisher Erfasste bleibt erhalten.",
    "backfill.cancel": "Import stoppen",
    "backfill.cancelledNote": "Gestoppt. Alles bisher Erfasste bleibt erhalten.",
    "backfill.unsupportedNote": "Dieser Postfachtyp kann nicht r\xFCckwirkend importiert werden \u2014 ab jetzt werden nur neue E-Mails erfasst.",
    "backfill.narrowingNote": "F\xFCr dieses Postfach lief bereits ein gr\xF6\xDFerer Zeitraum; der Import-Zeitraum kann nur erweitert, nicht verkleinert werden.",
    "backfill.staleUpdated": "Zuletzt aktualisiert vor {duration} \u2014 kein aktueller Fortschritt.",
    // Connected inboxes (Einstellungen → Integrationen).
    "connectors.title": "Verbundene Postf\xE4cher",
    "connectors.sub": "Postf\xE4cher, die dein CRM automatisch f\xFCllen. Trenne eines bei Bedarf \u2014 bereits erfasste Datens\xE4tze bleiben.",
    "connectors.loading": "Verbindungen werden geladen\u2026",
    "connectors.loadFailed": "Verbindungen konnten nicht geladen werden.",
    "connectors.empty": "Noch kein Postfach verbunden.",
    "connectors.connectCta": "Postfach verbinden",
    "connectors.provGmail": "Gmail",
    "connectors.provGcal": "Google Kalender",
    "connectors.provGraph": "Microsoft",
    "connectors.provImap": "IMAP-Postfach",
    "connectors.statusConnected": "Aktiv",
    "connectors.statusPending": "Ausstehend \u2014 noch nicht best\xE4tigt aktiv",
    "connectors.statusReauth": "Neu verbinden n\xF6tig",
    "connectors.statusError": "Sync-Fehler",
    "connectors.statusDisconnected": "Getrennt",
    "connectors.cannotSend": "Nur Erfassung \u2014 kein Versand",
    "connectors.reconnectToSend": "Verbinden Sie dieses Postfach neu, um daraus zu senden. Ein Postfach, das vor der Versandfunktion verbunden wurde, l\xE4sst sich nicht nachtr\xE4glich erweitern \u2014 der Anbieter erteilt die Sendeerlaubnis nur bei einer neuen Verbindung.",
    "connectors.lastSynced": "Zuletzt synchronisiert {at}",
    "connectors.neverSynced": "Wartet auf die erste Synchronisierung",
    "connectors.nextCheck": "N\xE4chste Pr\xFCfung ~{at}",
    "connectors.polled": "Wird gepollt (kein Push-Abo)",
    "connectors.pushRenewal": "Push-Erneuerung bis {at}",
    "connectors.notConfigured": "Die Mail-Erfassung ist in dieser Installation nicht konfiguriert.",
    "connectors.reconnect": "Neu verbinden",
    "connectors.disconnect": "Trennen",
    "connectors.disconnectTitle": "Dieses Postfach trennen?",
    "connectors.disconnectBody": "Dies l\xF6scht die f\xFCr dieses Postfach gespeicherte Zugangsdaten. Die Erfassung stoppt sofort; alles bereits Erfasste bleibt in deinem CRM, und beim erneuten Verbinden wird wieder um Erlaubnis gebeten.",
    "connectors.disconnectBodyGoogleNote": "Google listet Margince unter Umst\xE4nden weiterhin unter den Drittanbieter-Zugriffen deines Kontos \u2014 entferne es dort, wenn du den Zugriff vollst\xE4ndig widerrufen m\xF6chtest.",
    "connectors.disconnectBodyMicrosoftNote": "Microsoft listet Margince unter Umst\xE4nden weiterhin unter den verbundenen Apps deines Kontos \u2014 entferne es dort, wenn du den Zugriff vollst\xE4ndig widerrufen m\xF6chtest.",
    "connectors.errRateLimited": "Der Anbieter drosselt uns. Die Erfassung l\xE4uft langsamer als sonst; es geht nichts verloren.",
    "connectors.errUnreachable": "Wir konnten den Anbieter nicht erreichen. Wir versuchen es weiter.",
    "connectors.errAuth": "Der Anbieter hat unsere Zugangsdaten abgelehnt. Neu verbinden, um fortzufahren.",
    "connectors.errHistoryGone": "Der \xC4nderungsverlauf des Anbieters ist abgelaufen. Die n\xE4chste Synchronisierung setzt neu an.",
    "connectors.errInternal": "Bei uns ist etwas schiefgelaufen. Wir haben gestoppt, statt unvollst\xE4ndige Daten zu erfassen.",
    "connectors.errUnknown": "Bei der Erfassung ist ein Problem aufgetreten, das wir noch nicht einordnen k\xF6nnen. Wir versuchen es weiter.",
    // Das OAuth-Rückkehrergebnis (Task 2): der Callback landet auf
    // #/settings/integrations/{outcome} — ein schließbarer Hinweis, gesteuert
    // von diesem Routensegment.
    "connectors.oauthOk": "Verbunden. Ihr Postfach erfasst jetzt.",
    "connectors.oauthDenied": "Sie haben den Zugriff abgelehnt \u2014 es wurde nichts verbunden.",
    "connectors.oauthError": "Die Verbindung konnte nicht hergestellt werden \u2014 bitte versuchen Sie es erneut.",
    // Zwei Fälle, für die "erneut versuchen" falsch wäre: der Anbieter hat die
    // Freigabe abgelehnt, und die API des Anbieters ist für diese Installation
    // nicht aktiviert (das kann keine Nutzeraktion beheben).
    "connectors.oauthRejected": "Der Anbieter hat die Verbindung abgelehnt. Best\xE4tigen Sie alle angefragten Berechtigungen und versuchen Sie es dann erneut.",
    "connectors.oauthMisconfigured": "Diese Installation kann die Verbindung noch nicht abschlie\xDFen \u2014 die API des Anbieters ist daf\xFCr nicht aktiviert. Ein Administrator muss sie aktivieren; das Server-Log nennt die betroffene API.",
    "connectors.dismissOutcome": "Schlie\xDFen",
    // Das immer sichtbare "Verbindung hinzufügen"-Element (Task 1): der
    // Leerzustand und die Fußzeile der Liste teilen sich dieselben Buttons für
    // noch nicht verbundene Anbieter.
    "connectors.addConnection": "Verbindung hinzuf\xFCgen",
    "connectors.googleSeparateNote": "Gmail und Google Kalender werden separat verbunden.",
    "connectors.providerNotConfigured": "{provider} ist in dieser Installation nicht konfiguriert.",
    // Das eingebettete IMAP-Verbindungsformular (Task 6).
    "connectors.imapConnectCta": "IMAP-Postfach verbinden",
    "connectors.imapModalTitle": "IMAP-Postfach verbinden",
    "connectors.imapHost": "IMAP-Server",
    "connectors.imapPort": "Port",
    "connectors.imapUsername": "E-Mail-Adresse",
    "connectors.imapSecret": "App-Passwort",
    "connectors.imapMailbox": "Postfach",
    "connectors.imapMaxMessages": "Nachrichten pro Synchronisierung",
    "connectors.imapSecretHint": "Verwende ein App-Passwort. Wir versiegeln es im Credential-Vault und lesen deine Mails nach Zeitplan, bis du trennst \u2014 beim Trennen wird es gel\xF6scht.",
    "connectors.imapSubmitCta": "Verbinden",
    "connectors.imapLoginRejected": "Das Postfach hat diese Zugangsdaten abgelehnt. Pr\xFCfe Server, E-Mail und App-Passwort.",
    "connectors.imapUnreachable": "Der Mailserver konnte nicht erreicht werden.",
    // Das Telegram-Connector-Panel (Task 17, Design §9.1-§9.2): ein Bot
    // verbindet sich für den gesamten Workspace — kein OAuth-Handshake,
    // sondern ein BotFather-Token im selben eingebetteten Formular wie beim
    // IMAP-Connector. Anders als bei den Mail-Anbietern bleibt die Verbindung
    // vor Ort bearbeitbar: das Ersetzen des Tokens läuft über PATCH, nie über
    // ein Trennen.
    "connectors.provTelegram": "Telegram",
    "connectors.telegramTitle": "Telegram-Bot",
    "connectors.telegramSub": "Ein Bot empf\xE4ngt und sendet Nachrichten f\xFCr den gesamten Workspace.",
    "connectors.telegramNotConfigured": "Messaging-Kan\xE4le sind in dieser Installation nicht konfiguriert.",
    "connectors.telegramConnectCta": "Telegram-Bot verbinden",
    "connectors.telegramEditToken": "Token ersetzen",
    "connectors.telegramDisconnectTitle": "Diesen Bot trennen?",
    "connectors.telegramDisconnectBody": "Dies l\xF6scht das gespeicherte Token und beendet das Abrufen neuer Nachrichten. Erfassung und Versand stoppen sofort; alles bereits Erfasste bleibt in deinem CRM.",
    "connectors.telegramModalTitle": "Telegram-Bot verbinden",
    "connectors.telegramEditTitle": "Bot-Token ersetzen",
    "connectors.telegramBotToken": "Bot-Token",
    "connectors.telegramBotTokenHint": "F\xFCge das Token ein, das BotFather beim Anlegen des Bots ausgegeben hat. Wir versiegeln es im Credential-Vault und zeigen es nie wieder an.",
    "connectors.telegramSubmitCta": "Verbinden",
    "connectors.telegramReplaceCta": "Token ersetzen",
    "connectors.telegramConnectedAs": "Verbunden als @{username}.",
    // Die Consumer-Mail-Liste des Workspace (CAP-PARAM-5).
    "consumerMail.title": "Consumer-Mail-Domains",
    "consumerMail.sub": "Mail von einem privaten Postfach legt weiterhin die Person an \u2014 nur eben keine Firma. Margince liefert eine Liste dieser Anbieter mit; erg\xE4nze, was fehlt, oder nimm eine Domain wieder heraus, die zu Unrecht darauf steht.",
    "consumerMail.domainLabel": "Domain",
    "consumerMail.domainPlaceholder": "anbieter.example",
    "consumerMail.kindLabel": "Was diese Domain ist",
    "consumerMail.kind.extra": "Consumer-Mail \u2014 niemals eine Firma",
    "consumerMail.kind.never": "Eine echte Firma \u2014 mitgelieferte Liste ignorieren",
    "consumerMail.add": "Hinzuf\xFCgen",
    "consumerMail.remove": "Entfernen",
    "consumerMail.none": "Nichts erg\xE4nzt. Die mitgelieferte Liste entscheidet \xFCber jede Domain.",
    "consumerMail.adminOnly": "Du hast keine Berechtigung, diese Liste zu \xE4ndern.",
    "consumerMail.addOnly": "Du kannst Consumer-Mail-Domains erg\xE4nzen. Die mitgelieferte Liste \xFCbersteuern und Eintr\xE4ge entfernen kann nur ein Admin.",
    "consumerMail.baselineTitle": "Mitgelieferte Liste",
    "consumerMail.baselineCount": "Margince liefert {total} bekannte Consumer-Mail-Domains mit.",
    "consumerMail.baselineSearchLabel": "Mitgelieferte Liste durchsuchen",
    "consumerMail.baselinePlaceholder": "gmail.com",
    "consumerMail.baselineNone": "Keine mitgelieferte Domain passt.",
    "consumerMail.baselineMore": "Die ersten {shown} von {matched} Treffern.",
    "ob.s4.googleVerifying": "Verbindung wird gepr\xFCft\u2026",
    "ob.s4.googleDenied": "Du hast die Google-Einwilligung abgelehnt",
    "ob.s4.googleFailed": "Die Google-Verbindung wurde nicht abgeschlossen",
    "ob.s4.googleRetry": "Es wurde nichts gespeichert. Versuch es jederzeit erneut \u2014 oder verbinde stattdessen \xFCber IMAP.",
    "ob.s4.imapHost": "IMAP-Host",
    "ob.s4.imapHostPlaceholder": "imap.gmail.com",
    "ob.s4.imapPort": "Port",
    "ob.s4.imapEmail": "E-Mail",
    "ob.s4.imapPassword": "App-Passwort",
    // NOSONAR: UI translation string, not a credential
    "ob.s4.imapMailbox": "Postfach",
    "ob.s4.imapMax": "Wie viele aktuelle E-Mails",
    "ob.s4.imapHint": "Nutz ein App-Passwort. Wir speichern es verschl\xFCsselt, beim Trennen wird es gel\xF6scht.",
    "ob.s4.imapConnect": "Testen und verbinden",
    "ob.s4.connecting": "Sichere Verbindung\u2026",
    "ob.s4.accessToggle": "Welchen Zugriff das gibt",
    "ob.s4.scope1Lead": "Wir lesen \u2014 wir m\xFCllen nichts voll.",
    "ob.s4.scope1Rest": "Deine Post wird automatisch zu Kontakten, Firmen und Aktivit\xE4ten.",
    "ob.s4.scope2Lead": "Wir senden nie etwas ohne deine Freigabe.",
    "ob.s4.scope2Rest": "Entw\xFCrfe warten in deinem Freigabe-Eingang.",
    "ob.s4.scope3Lead": "Deine Daten bleiben in deinem Workspace.",
    "ob.s4.scope3Rest": "Own-your-data \u2014 jederzeit alles exportieren oder l\xF6schen.",
    "ob.s4.scope4Lead": "Trennung mit einem Klick.",
    "ob.s4.scope4Rest": "Das CRM l\xE4uft weiter; es h\xF6rt nur auf zu erfassen.",
    "ob.s4.capturedTitle": "Postfach verbunden",
    "ob.s4.capturedBody": "Dein CRM baut sich selbst. Neue Post landet hier, sobald der erste Durchlauf l\xE4uft, meist in Minuten.",
    "ob.s4.enterCrm": "Ins CRM",
    "ob.s4.connectFailed": "Dieses Postfach lie\xDF sich nicht verbinden",
    "ob.s4.notNow": "Nicht jetzt",
    "ob.conv.threadLabel": "Einrichtungsgespr\xE4ch",
    "ob.conv.welcome": "Hallo, ich bin Margince. Ich baue dein CRM aus dem, was schon da ist, und zeige jede Quelle.",
    "ob.conv.welcomeMember": "Hallo, ich bin Margince. Dein Team ist schon eingerichtet. Zwei kurze Schritte, dann bist du drin.",
    "ob.conv.read.started": "Ich lese jetzt {host}. Ich sage dir, was ich finde.",
    "ob.conv.read.pages": "Bisher gelesene Seiten: {pages}.",
    "ob.conv.read.learnedField": "{field} gelernt: {value}",
    "ob.conv.read.extracting": "Das Durchsuchen ist fertig. Jetzt werte ich aus, was die Website \xFCber dein Gesch\xE4ft sagt.",
    "ob.conv.read.warning": "Hinweis: {warning}",
    "ob.conv.read.failed": "Ich konnte diese Website nicht lesen. Probiere eine andere URL oder sag es mir direkt.",
    "ob.conv.read.pollFailed": "Ich habe die Verbindung beim Lesen verloren. Was ich schon gefunden habe, bleibt erhalten.",
    "ob.conv.read.deferred": "Das Einlesen pausiert gerade. Ich setze es automatisch fort.",
    "ob.conv.clarify.intro": "Eine Sache musst du entscheiden. Die Website ist hier nicht eindeutig.",
    "ob.conv.clarify.entity": "Die Website nennt mehr als eine juristische Person. F\xFCr welche ist diese Installation?",
    "ob.conv.review.ready": "Ich habe die Zuordnung vorbereitet. Pr\xFCfe sie und best\xE4tige, was stimmt.",
    "ob.conv.company.confirmed": "Firmenprofil best\xE4tigt. Alles Gespeicherte tr\xE4gt seine Quelle.",
    "ob.conv.manual.chosen": "Ich tippe es selbst ein.",
    "ob.conv.voice.skipped": "Stimme erstmal \xFCberspringen.",
    "ob.conv.voice.uploadAdded": "{name} hinzugef\xFCgt.",
    "ob.conv.voice.speakerQuestion": "Dieses Transkript hat mehrere Sprecher. Wer davon bist du? Nur deine eigenen Worte z\xE4hlen.",
    "ob.conv.voice.speakerOptionDetail": "W\xF6rter: {words} \xB7 Beitr\xE4ge: {turns}",
    "ob.conv.voice.guideSpeaker": "Rechts wartet eine Sprecherwahl \u2014 w\xE4hle, welche Person du bist.",
    "ob.conv.voice.speakerFoot": "Deine Wahl gilt nur f\xFCr diese Datei.",
    "ob.conv.voice.speakerContinue": "Diese Person bin ich",
    "ob.conv.voice.continueSkippedStatus": "Erstmal \xFCbersprungen \u2014 sp\xE4ter in den Einstellungen nachholbar.",
    "ob.conv.voice.continueFailedStatus": "Deine Materialien sind sicher \u2014 versuch es erneut oder mach weiter und komm sp\xE4ter zur\xFCck.",
    "ob.conv.voice.continueDeferredStatus": "Hier ist nichts zu tun \u2014 mach weiter, der Rest l\xE4uft von selbst.",
    "ob.conv.voice.collectAsk": "Schick mir eigene Texte. Gespr\xE4chs-Transkripte sind am besten, Dokumente gehen auch.",
    "ob.conv.voice.composer": "F\xFCge hier deinen Text ein",
    "ob.conv.voice.dropHint": "Du kannst Dateien auch \xFCberall in dieses Gespr\xE4ch ziehen.",
    "ob.conv.voice.fileSkipped": "Ich kann {name} nicht lesen. Ich nehme .txt, .md, .vtt, .srt oder .json.",
    "ob.conv.voice.fileEmpty": "In {name} stehen keine W\xF6rter, also wurde nichts gez\xE4hlt.",
    "ob.conv.voice.reactionTranscript": "Behalten: {kept} von {total}. Nur deine Beitr\xE4ge z\xE4hlen. Gesprochenes sch\xE4rft am meisten.",
    "ob.conv.voice.reactionDocument": "Gez\xE4hlte W\xF6rter: {words}. Jedes Wort hier ist deins, also z\xE4hlen alle.",
    "ob.conv.voice.refusalUnattributed": "Das sieht nach einem Gespr\xE4ch aus, aber ich erkenne deine W\xF6rter nicht. Ich habe nichts gez\xE4hlt.",
    "ob.conv.voice.refusalSpeaker": "Ich konnte diesen Sprecher im Transkript nicht finden. Nichts wurde gez\xE4hlt.",
    "ob.conv.voice.refusalUnsupported": "Ich konnte diese Datei weder als Text noch als Transkript lesen. Nichts wurde gez\xE4hlt.",
    "ob.conv.voice.ingestFailed": "Ich konnte diese Quelle nicht hinzuf\xFCgen: {detail}",
    "ob.conv.voice.ingestUnexpected": "Ich konnte diese Quelle nicht hinzuf\xFCgen. Versuch es gleich noch einmal.",
    "ob.conv.voice.pasteAdd": "Ja, in meinen Korpus.",
    "ob.conv.voice.pasteDiscard": "Nein, verwerfen.",
    "ob.conv.voice.pasteSource": "Eingef\xFCgter Text",
    "ob.conv.voice.buildFloor": "Eigene W\xF6rter bisher: {words}. Ich brauche mindestens {min}, bevor ich bauen kann.",
    "ob.conv.voice.buildNudge": "Ich habe genug zum Bauen. Ab 4.000 W\xF6rtern wird deine Stimme deutlich sch\xE4rfer.",
    "ob.conv.voice.buildChip": "Mein Stimmprofil bauen",
    "ob.conv.voice.retryBuild": "Aufbau erneut versuchen",
    "ob.conv.voice.buildPollFailed": "Ich habe die Verbindung w\xE4hrend des Aufbaus verloren. Deine Texte bleiben erhalten. Versuche den Aufbau erneut.",
    "ob.conv.voice.statusBuilding": "Dein Stimmprofil entsteht",
    "ob.conv.voice.resultTitle": "Das ist deine Stimme, in deinen eigenen Worten.",
    "ob.conv.voice.resultLoading": "Ich lade, was der Aufbau gelernt hat.",
    "ob.conv.voice.resultEmpty": "Der Aufbau ist fertig, aber es gibt noch nichts zu zeigen. Du kannst ihn in den Einstellungen pr\xFCfen.",
    "ob.conv.voice.candidateNote": "Diese Version braucht deine Pr\xFCfung, bevor sie aktiv wird. Freigeben kannst du sie in den Einstellungen.",
    "ob.conv.voice.artifactTitle": "Stimm-Korpus",
    "ob.conv.voice.artifactBody": "Hier z\xE4hlen nur deine eigenen W\xF6rter. Jede Zahl kommt vom Server, nach dem Sprecher-Filter.",
    "ob.conv.voice.artifactEmpty": "Noch nichts gesammelt. H\xE4nge ein Transkript oder einen eigenen Text an.",
    "ob.conv.voice.meterWords": "Eigene W\xF6rter: {words} von {target}",
    "ob.conv.voice.meterBand": "Qualit\xE4t: {band}",
    "ob.conv.voice.manifestKept": "{kept} von {total} W\xF6rtern behalten",
    "ob.conv.voice.manifestWords": "{words} W\xF6rter",
    "ob.conv.voice.registerMix": "Register: {mix}",
    "ob.conv.voice.stageTitle": "Aufbau-Fortschritt",
    "ob.conv.corpus.words": "Eigene W\xF6rter jetzt im Korpus: {words}.",
    "ob.conv.corpus.band": "Korpusqualit\xE4t ist jetzt {band}.",
    "ob.conv.build.snapshot": "Ich friere deinen Korpus ein.",
    "ob.conv.build.extract": "Ich suche deine typischen Formulierungen.",
    "ob.conv.build.evaluate": "Ich teste Entw\xFCrfe gegen zur\xFCckgehaltene Proben.",
    "ob.conv.build.activate": "Ich aktiviere dein Stimmprofil.",
    "ob.conv.build.succeeded": "Dein Stimmprofil ist fertig.",
    "ob.conv.build.deferred": "Der Aufbau wartet auf Budget. Er l\xE4uft automatisch an.",
    "ob.conv.build.failed": "Der Aufbau wurde nicht fertig. Deine Texte bleiben erhalten, du kannst es jederzeit erneut versuchen.",
    "ob.conv.recap": "Das wei\xDF dein CRM jetzt, mit einer Quelle zu jedem Eintrag.",
    "ob.conv.consent": "Letzter Schritt: Was darf ich erfassen, und zu welchem Zweck? Nichts ist standardm\xE4\xDFig aktiv.",
    "ob.conv.done": "Einrichtung abgeschlossen. Dein CRM ist bereit.",
    "ob.conv.composer": "Frag mich, oder gib deine Website ein",
    "ob.conv.clarify.question": "{question}",
    "ob.conv.clarify.optionDetail": "{detail}",
    "ob.conv.clarify.dismiss": "\xDCberspringen - ich trage es selbst ein",
    "ob.conv.clarify.keepMine": "Meinen Wert behalten",
    "ob.conv.review.skipped": "Du hast \xFCbersprungen: {fields}. Du kannst sie jederzeit bearbeiten.",
    "ob.conv.clarify.applyFailed": "Ich konnte diese Wahl nicht \xFCbernehmen: {detail} W\xE4hle bitte erneut.",
    "ob.conv.clarify.applyMissing": "Der Server hat diese Wahl nicht best\xE4tigt. W\xE4hle bitte erneut.",
    "ob.conv.loadFailed": "Ich konnte deine Einrichtung nicht pr\xFCfen. Bitte versuche es erneut.",
    "ob.conv.retry": "Erneut versuchen",
    "ob.conv.connect.persistFailed": "Ich konnte den Abschluss nicht speichern. Versuche es erneut.",
    "ob.conv.review.title": "Hier ist alles, was ich gefunden habe. Korrigiere mich.",
    "ob.conv.review.showMore": "Ganzen Text zeigen",
    "ob.conv.review.showLess": "Weniger zeigen",
    "ob.conv.review.continue": "Weiter",
    "ob.conv.review.progressLabel": "Ausgef\xFCllte Pflichtfelder",
    "ob.conv.review.requiredRemaining.one": "{count} Feld n\xF6tig, bevor du fortfahren kannst",
    "ob.conv.review.requiredRemaining.other": "{count} Felder n\xF6tig, bevor du fortfahren kannst",
    "ob.conv.review.requiredDone": "Nichts weiter n\xF6tig \u2014 du kannst fortfahren.",
    "ob.conv.review.confirmQuestionOpen": "Eine Entscheidung ist noch offen. Beantworte sie, um fortzufahren.",
    "ob.conv.triage.stateRequired": "erforderlich, noch leer",
    "ob.conv.triage.stateEmpty": "leer",
    "ob.conv.triage.stateTyped": "von dir eingetragen",
    "ob.conv.triage.stateStored": "aus deinem Profil",
    "ob.conv.triage.stateQuoted": "aus deinem Impressum gelesen",
    "ob.conv.triage.emptyHint": "Hier steht noch nichts. Trag es ein, wenn es z\xE4hlt.",
    "ob.conv.triage.legalNotPublished": "Nicht auf deinem Impressum angegeben. Trag es selbst ein.",
    "ob.conv.triage.legalNotChecked": "Ich habe kein Impressum auf deiner Website gefunden, das ich pr\xFCfen k\xF6nnte. Trag es selbst ein.",
    "ob.conv.triage.legalUnpicked": "Dein Impressum nennt mehr als ein Unternehmen. W\xE4hl aus, welches deins ist, dann trage ich es ein.",
    "ob.conv.triage.omittedLabel": "Ausgelassen, nicht geraten",
    "ob.conv.triage.omittedField": "{field}: {reason}",
    "ob.conv.triage.mapLabel": "Zu einem Abschnitt springen",
    "ob.conv.triage.sectionBlocking": "{count} n\xF6tig, um fortzufahren",
    "ob.conv.triage.sectionAdvisory": "{count} pr\xFCfenswert",
    "ob.conv.triage.blockingHead": "N\xF6tig, um fortzufahren",
    "ob.conv.triage.advisoryHead": "Pr\xFCfenswert",
    "ob.conv.triage.sectionSettled": "Hier ist nichts offen",
    "ob.conv.triage.sectionMore": "+{count} weitere",
    "ob.conv.triage.restTitle": "Hintergrund, keine Aufgabe",
    "ob.conv.triage.looksSolid": "Sieht belegt aus \xB7 {count}",
    "ob.conv.triage.companyWebsite": "Website",
    "ob.conv.triage.sourceCount": "{count} Quelle",
    "ob.conv.triage.peopleLabel": "Personen",
    "ob.conv.triage.peopleCount": "{count} gefunden",
    "ob.conv.triage.peopleEmpty": "Keine Personen auf deiner Website gefunden.",
    "ob.conv.triage.factsLabel": "Fakten",
    "ob.conv.triage.factsCount": "{count} gefunden",
    "ob.rail.spend": "Tokens f\xFCr dieses Setup",
    "ob.rail.tokensUnit": "Tok.",
    "ob.conv.scene.step": "Schritt {n} von {m} \xB7 {label}",
    "ob.conv.scene.detour": "Ein kurzer Umweg",
    "ob.conv.scene.decisionSub": "Deine Website nennt mehrere Gesellschaften. Die gew\xE4hlte steht auf jeder Rechnung.",
    "ob.conv.scene.continue": "Weiter",
    "ob.conv.scene.candidates": "{count} Kandidaten",
    "ob.conv.connect.sceneTitle": "Verbinde deine Konten.",
    "ob.conv.connect.sceneSub": "Ich baue Kontakte, Firmen und Historie aus dem, was schon im Postfach liegt.",
    "ob.conv.connect.mailboxTitle": "Dein Postfach",
    "ob.conv.connect.mailboxHint": "W\xE4hle eins. Von hier kommen deine Kontakte, Firmen und Historie.",
    "ob.conv.connect.networkTitle": "Dein Netzwerk",
    "ob.conv.connect.networkHint": "Optional, aber lohnend. Macht aus Bekannten Accounts und beobachtet sie auf Trigger.",
    "ob.conv.connect.required": "erforderlich",
    "ob.conv.connect.recommended": "empfohlen",
    "ob.conv.connect.gmailBrings": "Mail, Kontakte und Kalender von Google",
    "ob.conv.connect.microsoftBrings": "Mail, Kontakte und Kalender \xFCber die Graph-API",
    "ob.conv.connect.imapBrings": "Jeder andere Mail-Host, mit App-Passwort",
    "ob.conv.connect.linkedinAuth": "Profillink, nur lesend",
    "ob.conv.connect.scopeGoogle": "OAuth, Lese- und Sendeberechtigung",
    "ob.conv.connect.scopeMicrosoft": "OAuth, Graph API",
    "ob.conv.connect.scopeImap": "Jeder andere Anbieter, App-Passwort",
    "ob.conv.connect.connectCta": "verbinden \u2192",
    "ob.conv.connect.connectedCta": "verbunden",
    "ob.conv.connect.blockedCard": "Du hast schon ein Postfach gew\xE4hlt. Trenne es in den Einstellungen, um zu wechseln.",
    "ob.conv.connect.guaranteesToggle": "Was Verbinden tats\xE4chlich bedeutet",
    "ob.conv.connect.railPromise": "Wir lesen nur, und nichts wird ohne deine Freigabe gesendet.",
    "ob.conv.connect.dialogHeadlineAccess": "Zugriff auf {name} n\xF6tig",
    "ob.conv.connect.dialogHeadlineImap": "Verbinde deinen Mail-Host",
    "ob.conv.connect.dialogIntro": "{brings}. Ich lese es einmal, um deine Kontakte und Historie aufzubauen, und halte es danach synchron.",
    "ob.conv.connect.dialogClose": "Schlie\xDFen",
    "ob.conv.connect.linkedinName": "LinkedIn",
    "ob.conv.connect.linkedinConnected": "Verbunden",
    "ob.conv.connect.linkedinSkippedNote": "\xDCbersprungen: sp\xE4ter in den Einstellungen nachholbar",
    "ob.conv.connect.rosterFailedTitle": "Postf\xE4cher konnten nicht gepr\xFCft werden",
    "ob.conv.connect.rosterFailedBody": "Beim Laden deines Verbindungsstatus ist etwas schiefgelaufen. Versuche es erneut, bevor du einen Anbieter ausw\xE4hlst.",
    "ob.conv.voice.sceneTitle": "Zeig mir, wie du schreibst.",
    "ob.conv.voice.sceneSub": "Dieses CRM entwirft jede Mail in deinen Worten, und ohne deine Freigabe geht nichts raus.",
    "ob.conv.voice.heroBody": "Es lernt Ton, Rhythmus und Formulierung aus deinen Texten, aus keinen anderen.",
    "ob.conv.voice.whyToggle": "Warum das z\xE4hlt",
    "ob.conv.voice.dropTitle": "Leg deine Texte hier ab",
    "ob.conv.voice.dropSub": "Gesendete Mails eignen sich am besten, weil sie zeigen, wie du schreibst, wenn du etwas willst.",
    "ob.conv.voice.browse": "Dateien w\xE4hlen",
    "ob.conv.voice.pasteInstead": "Stattdessen Text einf\xFCgen",
    "ob.conv.voice.sourcesTitle": "Quellen",
    "ob.conv.voice.meterLabel": "Fortschritt zum Minimum von {min} W\xF6rtern",
    "ob.conv.voice.meterProgress": "{words} von {min} W\xF6rtern",
    "ob.conv.voice.meterReady": "{words} W\xF6rter \u2014 genug f\xFCr den Aufbau. Mehr sch\xE4rft es weiter.",
    "ob.conv.voice.footReady": "Das Training dauert etwa eine Minute. Du siehst ein Beispiel, bevor etwas gespeichert wird.",
    "ob.conv.voice.footFloor": "Mindestens {min} W\xF6rter. Darunter kopiert das Modell nur Formulierungen.",
    "ob.conv.voice.buildingTitle": "Ich lerne deine Stimme",
    "ob.conv.voice.buildingMeta": "{words} W\xF6rter, {sources} Quellen",
    "ob.conv.voice.resultSub": "Lies zuerst das Beispiel. Passt es, best\xE4tige. Passt es nicht, gib mir mehr Quellen und ich baue neu.",
    "ob.conv.voice.resultSubNoSample": "Dein Korpus reicht noch nicht f\xFCr ein Beispiel. Das hat der Aufbau gelernt. F\xFCg Quellen hinzu.",
    "ob.conv.voice.resultContinue": "Das bin ich",
    "ob.conv.voice.sampleEyebrow": "Beispiel, nicht gesendet",
    "ob.conv.voice.sampleAnother": "Anderes Szenario",
    "ob.conv.voice.sampleSubjectLabel": "Betreff",
    "ob.conv.voice.sampleWhyTag": "Warum",
    "ob.conv.voice.dimensionsTitle": "Gemessene Dimensionen",
    "ob.conv.voice.dimensionsCount": "Gemessen: {count}",
    "ob.conv.voice.dimSentenceName": "Satzl\xE4nge",
    "ob.conv.voice.dimSentencePoleLow": "Knapp",
    "ob.conv.voice.dimSentencePoleHigh": "Ausf\xFChrlich",
    "ob.conv.voice.dimSentenceMeasured": "Mittel",
    "ob.conv.voice.dimSentenceEvidence": "Im Schnitt {count} W\xF6rter pro Satz.",
    "ob.conv.scene.evidence": "Beleg",
    "ob.conv.scene.hideEvidence": "Beleg ausblenden",
    "ob.conv.scene.whyThis": "Was ich gelesen habe",
    "ob.conv.scene.foundOn": "Gefunden auf",
    "ob.conv.guide.decision": "Ich brauche eine Entscheidung von dir: {question} Sie steht rechts, mit den Belegen zu jeder Option.",
    "ob.conv.guide.reviewBlocked.one": "Deine Pr\xFCfung ist rechts bereit. {count} Feld blockiert die \xDCbernahme.",
    "ob.conv.guide.reviewBlocked.other": "Deine Pr\xFCfung ist rechts bereit. {count} Felder blockieren die \xDCbernahme.",
    "ob.conv.guide.reviewAdvisory.one": "Deine Pr\xFCfung ist rechts bereit. Nichts blockiert dich; {count} Punkt ist einen Blick wert.",
    "ob.conv.guide.reviewAdvisory.other": "Deine Pr\xFCfung ist rechts bereit. Nichts blockiert dich; {count} Punkte sind einen Blick wert.",
    "ob.conv.guide.reviewClean": "Deine Pr\xFCfung ist rechts bereit. Sie sieht sauber aus, pr\xFCfe was du willst und \xFCbernimm, wenn du bereit bist.",
    "ob.conv.guide.attentionHeading": "Diese brauchen deine Eingabe",
    "ob.conv.guide.attentionGroup.blocking": "N\xF6tig, um fortzufahren",
    "ob.conv.guide.attentionGroup.decisions": "Braucht eine Entscheidung",
    "ob.conv.guide.attentionGroup.advisory": "Einen Blick wert",
    "ob.conv.guide.attentionStatus.blocks": "n\xF6tig zum Fortfahren",
    "ob.conv.guide.attentionStatus.empty": "noch leer",
    "ob.conv.guide.attentionStatus.decision": "braucht eine Entscheidung",
    "ob.conv.guide.attentionStatus.check": "einen Blick wert",
    "ob.conv.activity.steps": "{count} Schritte",
    "ob.conv.showField": "Zeig mir",
    "ob.conv.review.editDirectly": "Felder direkt bearbeiten",
    "ob.conv.review.backToDossier": "Zur\xFCck zum Dossier",
    "ob.conv.review.proposalFallback": "Ich konnte die vorbereitete Zuordnung nicht laden. Pr\xFCfe direkt, was ich gelesen habe. Jedes Feld beh\xE4lt seine Quelle.",
    "ob.conv.review.confirmFailed": "Ich konnte noch nicht speichern: {detail} Korrigiere das und \xFCbernimm erneut.",
    "ob.conv.review.confirmVersionSkew": "Deine Pr\xFCfung hat gerade neuere Daten bekommen. Schau nach und dr\xFCck erneut Weiter.",
    "ob.conv.review.confirmVersionSkewStuck": "Es hat sich noch nichts ge\xE4ndert, Weiter w\xFCrde erneut scheitern. Schau nach oder pr\xFCf gleich.",
    "ob.conv.review.confirmNotReady": "Dieser Read hat noch keinen Entwurf. Pr\xFCf erneut, wenn er fertig ist, oder starte neu.",
    "ob.conv.review.confirmCheckFailed": "Der Read ist best\xE4tigt, aber die Firma lud nicht. Pr\xFCf es gleich noch einmal.",
    "ob.conv.artifact.empty": "Noch nichts gelesen. Nenn mir eine Website und dieses Panel f\xFCllt sich mit belegten Funden.",
    "ob.conv.results.continue": "Weiter",
    "ob.conv.results.artifactTitle": "Einrichtung im \xDCberblick",
    "ob.conv.results.artifactBody": "Womit dein CRM startet. Hier steht nichts, das nicht wirklich passiert ist.",
    "ob.conv.results.company": "Firmenprofil f\xFCr {name} best\xE4tigt. Alles Gespeicherte tr\xE4gt seine Quelle.",
    "ob.conv.results.companyUnsaved": "Deine Firmendaten sind noch nicht gespeichert. Du kannst sie sp\xE4ter in den Einstellungen vervollst\xE4ndigen.",
    "ob.conv.results.voiceBuilt": "Dein Stimmprofil ist gebaut. Entw\xFCrfe klingen nach dir.",
    "ob.conv.results.voiceSkipped": "Noch kein Stimmprofil. Entw\xFCrfe nutzen eine neutrale Startstimme; deins kannst du sp\xE4ter in den Einstellungen bauen.",
    "ob.conv.recap.back": "Willkommen zur\xFCck. Hier stehen wir.",
    "ob.conv.recap.company": "Dein Firmenprofil f\xFCr {name} ist best\xE4tigt.",
    "ob.conv.recap.companyUnsaved": "Deine Firmendaten sind noch nicht gespeichert. Du kannst sie in den Einstellungen vervollst\xE4ndigen.",
    "ob.conv.recap.voiceBuilt": "Dein Stimmprofil ist gebaut. Entw\xFCrfe k\xF6nnen nach dir klingen.",
    "ob.conv.recap.voiceSkipped": "Du hast das Stimmprofil \xFCbersprungen. Entw\xFCrfe nutzen eine neutrale Startstimme.",
    "ob.conv.recap.corpus": "Dein Korpus enth\xE4lt bereits {words} deiner eigenen W\xF6rter.",
    "ob.conv.recap.readTerminal": "Willkommen zur\xFCck. {host} ist gelesen: {count} belegte Funde, unten bereit.",
    "ob.conv.recap.readReading": "Willkommen zur\xFCck. Ich lese {host} noch. Seiten bisher: {pages}.",
    "ob.conv.recap.readFailed": "Willkommen zur\xFCck. Mein fr\xFCherer Lesevorgang von {host} wurde nicht fertig. Nenn mir wieder eine Website oder erz\xE4hl es mir direkt.",
    "ob.conv.recap.readDeferred": "Willkommen zur\xFCck. Mein Lesevorgang von {host} pausiert gerade. Nenn mir wieder eine Website oder erz\xE4hl es mir direkt.",
    "ob.conv.connect.pick": "W\xE4hle einen Anbieter, um genau zu sehen, was das Verbinden tut. Oder \xFCberspringe es und verbinde sp\xE4ter in den Einstellungen.",
    "ob.conv.linkedin.cardBody": "Macht aus deinem Netzwerk Firmen und Kontakte, und meldet, wenn jemand aus deinem Netzwerk den Job wechselt.",
    "ob.conv.linkedin.limitsToggle": "Was Margince sehen kann und was nicht",
    "ob.conv.linkedin.scope1Lead": "Deine Kontaktliste \u2014",
    "ob.conv.linkedin.scope1Rest": "Name, Position, Unternehmen und das Datum der Vernetzung.",
    "ob.conv.linkedin.scope2Lead": "Sonst nichts.",
    "ob.conv.linkedin.scope2Rest": "Keine Nachrichten, keine Beitr\xE4ge, keine Profilbesuche, keine Aktivit\xE4ten.",
    "ob.conv.linkedin.scope3Lead": "Dein Netzwerk bleibt deins.",
    "ob.conv.linkedin.scope3Rest": "Es wird dir zugeordnet, nie dem Unternehmen, und beim Trennen wird es entfernt.",
    "ob.conv.linkedin.scope4Lead": "Niemand wird kontaktiert.",
    "ob.conv.linkedin.scope4Rest": "Das Verbinden verschickt keine Einladungen und keine Nachrichten \u2014 nie.",
    "ob.conv.linkedin.neverContacts": "Deine Kontakte werden nie zu CRM-Kontakten. Sie beantworten nur: Wer hier kennt sie schon?",
    "ob.conv.linkedin.profileLabel": "Deine LinkedIn-Profil-URL",
    "ob.conv.linkedin.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "ob.conv.linkedin.profileWhy": "So geh\xF6rt das Netzwerk dir: \u201EAnna kennt sie\u201C, nie \u201Edas Unternehmen kennt sie\u201C.",
    "ob.conv.linkedin.authorize": "Mit LinkedIn autorisieren",
    "ob.conv.linkedin.appPending": "Unsere LinkedIn-App wartet noch auf Freigabe, es synchronisiert nichts. Lade solange Connections.csv hoch.",
    "ob.conv.linkedin.skip": "LinkedIn vorerst \xFCberspringen",
    "ob.conv.linkedin.connected": "LinkedIn autorisiert. Deine Kontakte werden synchronisiert, sobald die App freigegeben ist.",
    "ob.conv.linkedin.skipped": "LinkedIn \xFCbersprungen. Sie k\xF6nnen es jederzeit in den Einstellungen verbinden.",
    "ob.conv.connect.skip": "Verbinden vorerst \xFCberspringen",
    "ob.conv.connect.artifactTitle": "Postfach-Verbindung",
    "ob.conv.connect.artifactEmpty": "W\xE4hle im Gespr\xE4ch einen Anbieter, dann \xF6ffnet sich hier sein Verbindungs-Panel.",
    "ob.conv.next.decisionOne": "1 Entscheidung offen",
    "ob.conv.next.build": "Bereit, deine Stimme zu bauen",
    // Die Setup-Leiste: fünf Stationen, je ein Wort. Lang genug, den Schritt zu
    // benennen, kurz genug, dass fünf davon bei 10px in eine Spalte passen.
    "ob.rail.read": "Lesen",
    "ob.rail.confirm": "Best\xE4tigen",
    "ob.rail.voice": "Stimme",
    "ob.rail.ready": "Fertig",
    "ob.rail.connect": "Verbinden",
    // --- das Tor: der erste Screen nach der Anmeldung ----------------------
    // Eine Frage und sonst nichts. Niemand soll das ganze Werkzeug auf dem
    // ersten Screen treffen, also nennt das Tor, was es tut, was es den Leser
    // kostet (zwei Minuten) und wer entscheidet (er selbst) — und fragt dann
    // einmal.
    "ob.gate.title": "Hallo {name}, ich bin die Margince-KI.",
    "ob.gate.titleAnonymous": "Ich bin die Margince-KI.",
    "ob.gate.sub": "Ich lese deine Website und entwerfe dein Firmenprofil. Du gibst frei, bevor ich speichere. Zwei Minuten.",
    "ob.gate.trustToggle": "So funktioniert es",
    "ob.gate.trustBody": "Ich lese nur \xF6ffentliche Seiten. Nichts wird gespeichert, bevor du best\xE4tigst, und ohne deine Freigabe geht nie etwas raus.",
    "ob.gate.field": "Deine Website-Adresse",
    "ob.gate.placeholder": "deinefirma.de",
    "ob.gate.submit": "Meine Website lesen",
    "ob.gate.altPrompt": "Keine Website zur Hand?",
    "ob.gate.altAction": "Die Angaben selbst eintragen",
    "ob.gate.invalidUrl": "Das sieht nicht wie eine Web-Adresse aus. Versuch es als deinefirma.de.",
    // Ein String für zwei Fehler, die für den Leser gleich aussehen: die
    // Anfrage kam nie an, oder das Lesen begann und wurde nicht fertig.
    // {detail} ist die Erklärung des Servers und kann leer sein — der Satz muss
    // also auch ohne sie tragen.
    "ob.gate.startFailed": "Ich konnte diese Website nicht lesen. {detail} Versuch eine andere Adresse, oder gib die Daten selbst ein.",
    // Ein aufgeschobenes Lesen ist vertagt, nicht kaputt: der Server kommt darauf
    // zurück. Der Satz sagt also, was stimmt, und nennt beide Türen, ohne dass
    // der Leser irgendetwas reparieren soll.
    "ob.gate.readPaused": "Dieses Lesen pausiert. {detail} Es l\xE4uft von selbst weiter \u2014 oder nenn mir eine andere Adresse.",
    // --- das Lese-Theater --------------------------------------------------
    // Sichtbar gemachtes Volumen. Die Schnittstelle liefert keinen Nenner für
    // die Seitenzahl, also ist jede Zahl hier ein offener Zähler — nie "14 von
    // 18", nie ein Balken mit bekanntem Ende, denn die Gesamtzahl zu erfinden
    // hieße, Daten zu erfinden.
    "ob.scan.title": "Ich lese {host}",
    "ob.scan.sub": "Jeder Fakt beh\xE4lt seine Quellseite, du kannst alles nachpr\xFCfen.",
    "ob.scan.doneTitle": "{host} gelesen",
    "ob.scan.doneSub": "{facts} Fakten und {fields} Profilfelder, jeweils mit der Seite, von der sie kommen. Ich \xF6ffne deine Durchsicht.",
    "ob.scan.phaseCrawling": "Ich hole Seiten",
    "ob.scan.phaseExtracting": "Ich ermittle, was du verkaufst",
    "ob.scan.phaseQueued": "In der Warteschlange, startet gleich",
    "ob.scan.phaseDeferred": "Vorerst pausiert",
    "ob.scan.pagesRead": "{pages} Seiten gelesen",
    "ob.scan.pagesSkipped": "{count} \xFCbersprungen",
    "ob.scan.factsSoFar": "{count} Fakten bisher",
    "ob.scan.stillReading": "lese noch",
    "ob.scan.pageStripLabel": "Bisher gelesene Seiten",
    "ob.scan.logLabel": "Die Seiten, die ich gerade durchgehe, neueste zuerst",
    "ob.scan.pageFetched": "{url} \u2014 gelesen",
    "ob.scan.pageSkipped": "{url} \u2014 \xFCbersprungen: {reason}",
    "ob.scan.pageFailed": "{url} \u2014 nicht lesbar: {reason}",
    "ob.scan.pageNoReason": "kein Grund erfasst",
    "ob.scan.pageStatusFetched": "gelesen",
    "ob.scan.pageStatusSkipped": "\xFCbersprungen: {reason}",
    "ob.scan.pageStatusFailed": "nicht lesbar: {reason}",
    "ob.scan.skipReason.robots": "die Seite hat mich gebeten, sie nicht zu lesen",
    "ob.scan.skipReason.offDomain": "sie liegt auf einer anderen Domain",
    "ob.scan.skipReason.pageCap": "ich hatte schon so viele Seiten gelesen, wie ein Read erlaubt",
    "ob.scan.skipReason.byteCap": "dieses Lesen hatte schon so viel Text aufgenommen, wie erlaubt ist",
    "ob.scan.skipReason.unreadable": "ich konnte die Seite nicht lesen",
    "ob.scan.transparency": "Transparenz",
    "ob.scan.costLine": "{calls} Aufrufe \xB7 {tokens} Tokens \xB7 {cost}",
    "ob.scan.costPending": "noch keine Modellaufrufe berechnet",
    "ob.scan.costUnpriced": " \xB7 nicht bepreiste Nutzung vorhanden",
    // --- das Live-Panel: der belegte Datensatz baut sich selbst ------------
    "ob.live.headReading": "Ich lese {host}",
    "ob.live.headDone": "{host} gelesen",
    "ob.live.nothingSaved": "Noch ist nichts gespeichert. Wenn ich fertig bin, zeige ich dir alles.",
    "ob.live.summaryHeading": "Das habe ich verstanden",
    "ob.live.summaryYouAre": "Du bist",
    "ob.live.summaryYouSell": "Du verkaufst",
    "ob.live.summaryYouSellTo": "Du verkaufst an",
    "ob.live.summaryVolume": "{facts} Fakten aus {pages} Seiten, schon eingetragen. \xD6ffne einen Abschnitt, um ihn zu pr\xFCfen.",
    "ob.live.stepWebsite": "Aus dem Lesen deiner Website",
    "ob.live.stepVoice": "Deine Schreibstimme",
    "ob.live.stepConnect": "Postfach und Kalender",
    "ob.live.stateDone": "fertig",
    "ob.live.stateNow": "l\xE4uft",
    "ob.live.stateWaiting": "wartet",
    "ob.live.review": "Pr\xFCfen",
    "ob.live.hide": "Ausblenden",
    "ob.live.countFields": "{count} Felder",
    "ob.live.countFacts": "{count} Fakten",
    "ob.live.countPeople": "{count} Lead-Vorschl\xE4ge",
    "ob.live.countPages": "{read} gelesen \xB7 {skipped} \xFCbersprungen",
    "ob.live.cardIdentity": "Firmenidentit\xE4t",
    "ob.live.cardPositioning": "Positionierung und Vertriebsansatz",
    "ob.live.cardPeople": "Gefundene Personen",
    "ob.live.cardCoverage": "Was ich gelesen und was ich \xFCbersprungen habe",
    "ob.live.cardVoice": "Stimmprofil",
    "ob.live.cardConnect": "Verbunden",
    "ob.live.voiceNotBuilt": "noch nicht gebaut",
    "ob.live.connectNone": "nichts verbunden",
    "ob.live.noValue": "\u2014",
    "ob.live.peopleEmpty": "Noch niemand. Ich schlage eine Person nur vor, wenn die Seite Name und Rolle nennt.",
    "ob.live.coverageWarning": "Hinweis",
    "ob.live.coverageStopped": "Vorzeitig beendet",
    "ob.live.stoppedPageCap": "Ich habe das Seitenlimit f\xFCr einen Lesevorgang erreicht. Es gibt also mehr auf deiner Website, das ich nicht ge\xF6ffnet habe.",
    "ob.live.stoppedByteCap": "Ich habe das Gr\xF6\xDFenlimit f\xFCr einen Lesevorgang erreicht. Es gibt also mehr auf deiner Website, das ich nicht ge\xF6ffnet habe.",
    "ob.live.stoppedBudget": "Ich habe das Budget f\xFCr einen Lesevorgang erreicht. Es gibt also mehr auf deiner Website, das ich nicht ge\xF6ffnet habe.",
    "ob.live.stoppedDeadline": "Mir ist die Zeit f\xFCr einen Lesevorgang ausgegangen. Es gibt also mehr auf deiner Website, das ich nicht ge\xF6ffnet habe.",
    "ob.live.coverageSkipped": "\xDCbersprungen",
    "ob.live.coverageFailed": "Nicht lesbar",
    "ob.live.coverageClean": "Jede Seite, die ich versucht habe, kam zur\xFCck. Nichts wurde \xFCbersprungen, nichts ist fehlgeschlagen.",
    // --- Fakten: Vorschaukarte und die ganze Tabelle -----------------------
    "ob.facts.title": "Fakten",
    "ob.facts.catCompany": "Firma",
    "ob.facts.catOffering": "Angebot",
    "ob.facts.catMarket": "Markt",
    "ob.facts.catSignal": "Signal",
    "ob.facts.catAll": "Alle",
    "ob.facts.mixLabel": "Fakten nach Kategorie",
    "ob.facts.selected": "{selected} von {total} werden gespeichert",
    "ob.facts.selectAll": "Alle ausw\xE4hlen",
    "ob.facts.clearAll": "Auswahl aufheben",
    "ob.facts.previewNote": "Gezeigt werden die {count} Fakten mit der h\xF6chsten Konfidenz.",
    "ob.facts.openTable": "Ganze Tabelle \xF6ffnen",
    "ob.facts.tableTitle": "Alle Fakten, die ich gelesen habe",
    "ob.facts.search": "Fakten durchsuchen",
    "ob.facts.hits": "{hits} von {total}",
    "ob.facts.colSave": "Speichern",
    "ob.facts.colCategory": "Kategorie",
    "ob.facts.colFact": "Fakt",
    "ob.facts.colSource": "Quelle",
    "ob.facts.colConfidence": "Konfidenz",
    "ob.facts.rowSave": "Diesen Fakt speichern: {fact}",
    "ob.facts.noMatch": "Zu dieser Suche passt nichts.",
    "ob.facts.empty": "Ich habe die Website gelesen, aber keine einzelnen Fakten daraus gezogen. Was ich gelernt habe, steht in den Abschnitten dar\xFCber \u2014 jeweils mit Quelle.",
    "ob.facts.close": "Fertig",
    "ob.facts.closeTable": "Tabelle schlie\xDFen",
    "ob.facts.capReached": "Du kannst bis zu {max} Fakten speichern. Nimm einen heraus, um Platz f\xFCr einen anderen zu machen.",
    // --- der Gegenwert: was zwei Minuten wirklich gebracht haben -----------
    // Zahlen, kein Applaus. Jede Zelle ist eine echte Zahl von der
    // Schnittstelle, und eine Zelle ohne Zahl sagt das, statt eine Null zu
    // zeigen, die wie ein Ergebnis aussieht.
    "ob.payoff.lead": "Vor wenigen Minuten war das eine leere Installation.",
    "ob.payoff.leadResumed": "Das hier hat als leere Installation angefangen.",
    "ob.payoff.factsRead": "Fakten gelesen",
    "ob.payoff.factsConfirmed": "Fakten best\xE4tigt",
    "ob.payoff.peopleFound": "Personen gefunden",
    "ob.payoff.profileFields": "Profilfelder",
    "ob.payoff.voiceWords": "W\xF6rter deiner Stimme",
    "ob.payoff.pagesRead": "Seiten gelesen",
    "ob.payoff.voiceNotTrained": "Stimme noch nicht trainiert",
    "ob.payoff.body": "Alles darin kannst du korrigieren, und jeder Wert zeigt weiter auf die Seite, von der er kommt.",
    "ob.payoff.defaults": "Ich warte auf dein Ja und \xFCberschreibe nie deine Eingaben. Beides in Einstellungen \u2192 Autonomie.",
    "ob.payoff.seats": "Es fehlen nur noch deine Kollegen. Sitze sind kostenpflichtig, deshalb legst du sie unter Einstellungen \u2192 Nutzer selbst an.",
    "ob.payoff.understood": "Verstanden",
    // --- die Übergabe in die App ------------------------------------------
    "ob.enter.cta": "Margince \xF6ffnen",
    "ob.enter.assembling": "Dein Workspace wird zusammengestellt",
    // --- das Zurücklesen des Postfachs -------------------------------------
    // Ein anderer Vorgang als das Verbinden, und der Text muss die beiden
    // getrennt halten: Verbinden erteilt Zugriff, das Zurücklesen verbraucht
    // Budget, um den Verlauf zu lesen. Es liest nur und schreibt nichts,
    // solange der Leser nicht zustimmt.
    "ob.backread.heading": "Wie weit soll ich zur\xFCcklesen?",
    "ob.backread.window3m": "3 Monate \u2014 aktueller Kontext",
    "ob.backread.window6m": "6 Monate \u2014 empfohlen",
    "ob.backread.window12m": "12 Monate \u2014 ganzer Vertriebszyklus",
    "ob.backread.estimate": "Etwa {messages} Nachrichten in diesem Zeitraum.",
    "ob.backread.estimateHeuristic": "Aus dem Postfach gesch\xE4tzt, noch nicht gez\xE4hlt.",
    "ob.backread.estimateCost": "Ungef\xE4hr {cost} an Modellaufrufen.",
    "ob.backread.estimateFailed": "Ich konnte diesen Zeitraum nicht sch\xE4tzen: {detail} Du kannst trotzdem starten oder einen anderen w\xE4hlen.",
    "ob.backread.note": "Das Zur\xFCcklesen liest nur. Du siehst jede Person und Firma, bevor etwas geschrieben wird.",
    "ob.backread.start": "Verbinden und lesen",
    "ob.backread.startFailed": "Ich konnte das Zur\xFCcklesen nicht starten: {detail} Versuch es erneut, oder mach weiter und starte es sp\xE4ter in den Einstellungen.",
    "ob.backread.running": "Ich lese dein Postfach",
    "ob.backread.runningNote": "Du kannst das laufen lassen und weiterarbeiten. Ich mache dort weiter, wo ich stehen geblieben bin.",
    "ob.backread.queued": "In der Warteschlange. Es startet gleich.",
    "ob.backread.progress": "{scanned} von etwa {total} Nachrichten",
    "ob.backread.progressNoTotal": "{scanned} Nachrichten bisher",
    "ob.backread.tallyMessages": "Nachrichten gelesen",
    "ob.backread.tallyCaptured": "behalten",
    "ob.backread.tallySkipped": "ignoriert",
    "ob.backread.tallyPeople": "Personen gefunden",
    "ob.backread.tallyCompanies": "Firmen gefunden",
    "ob.backread.doneHeading": "Das steckt darin.",
    "ob.backread.doneNote": "Noch ist nichts geschrieben. Alles, was ich gefunden habe, wartet im Eingang auf deine Pr\xFCfung.",
    "ob.backread.failed": "Das Zur\xFCcklesen wurde gestoppt: {detail} Deine Verbindung ist in Ordnung \u2014 du kannst es in den Einstellungen erneut starten.",
    "ob.backread.cancelled": "Ich habe das Lesen gestoppt. Es wurde nichts geschrieben.",
    "ob.backread.cancelledPartial": "Ich habe das Lesen gestoppt. Was schon erfasst wurde, bleibt erhalten \u2014 es wartet im Eingang auf dich.",
    "ob.backread.cancelFailed": "Ich konnte das Lesen nicht stoppen: {detail} Versuch es erneut \u2014 es l\xE4uft in der Zwischenzeit weiter.",
    "ob.backread.detailUnavailable": "Etwas ist unerwartet schiefgelaufen.",
    "ob.backread.cancel": "Lesen stoppen",
    "ob.backread.explore": "In der Zeit Margince erkunden",
    "ob.backread.skip": "Verlauf jetzt nicht lesen",
    "auth.title": "Margince",
    "auth.checking": "Deine Sitzung wird gepr\xFCft\u2026",
    "auth.pageTitle": "Anmelden \xB7 Margince",
    "auth.loginTitle": "Bei Margince anmelden",
    // "eine Admin-Person", nicht "deine Administration": eine Administration ist
    // im Deutschen eine Stelle oder eine Tätigkeit, keine Person — der Rest des
    // Katalogs sagt durchgehend "Admin-Person". Und der zweite Satz nennt das Verb
    // statt des Nominalstils ("Eine Selbstregistrierung gibt es nicht").
    "auth.loginSub": "Konten legt eine Admin-Person an. Selbst registrieren kannst du dich nicht.",
    "auth.coreDisclosure": "Margince \xB7 KI-System",
    "auth.coreBoundary": "Ich kann deinen Kontext erst nutzen, nachdem Margince best\xE4tigt hat, dass du es bist.",
    // "Postfach", nicht "Mailbox": eine Mailbox ist im Deutschen der
    // Anrufbeantworter. Auf einer Zeile, die den Umfang des Zugriffs offenlegt,
    // benennt das eine andere Datenquelle als die englische Fassung.
    "auth.coreScope": "Dieser Kontext ist dein Postfach, dein Kalender und was ich \xF6ffentlich im Web lesen kann. Nichts anderes und nichts ohne deine Freigabe.",
    "auth.corePermission": "Ich nutze deine Berechtigungen.",
    "auth.coreCites": "Ich belege, was ich finde.",
    "auth.coreWaits": "Vor externen Aktionen warte ich auf deine Freigabe.",
    "auth.coreMarks": "Ich markiere jeden Wert, den ich geschrieben habe.",
    "auth.coreConfigured": "Konfiguriert",
    "auth.coreUnconfigured": "KI nicht konfiguriert",
    // "auch ohne", nicht "weiterhin": "weiterhin" ist zeitlich und liest sich neben
    // dem Hinweis "KI nicht konfiguriert" wie "noch, aber nicht mehr lange".
    "auth.coreStillWorks": "Das CRM funktioniert auch ohne.",
    "auth.coreDevelopment": "Entwicklungs-KI",
    "auth.coreModeCloud": "Cloud-Routing",
    "auth.coreModeLocal": "lokales Routing",
    "auth.coreModeHybrid": "hybrides Routing",
    "auth.coreModeNone": "kein Modell-Routing",
    // Die Nachbarwerte sind alle Betriebsarten; "Modus" ist dafür das deutsche
    // Wort, "Pfad" die Übersetzung von "path".
    "auth.coreModeDevelopment": "Offline-Entwicklungsmodus",
    "auth.coreProviderAnthropic": "Anthropic",
    "auth.coreProviderGemini": "Gemini",
    "auth.coreProviderOllama": "Ollama",
    "auth.coreProviderOpenAI": "OpenAI",
    "auth.coreProviderCompatible": "kompatibler Anbieter",
    "auth.coreProviderVllm": "vLLM",
    "auth.email": "E-Mail",
    // Der lokale Teil einer Adresse ist nie ein Pronomen — "du@" ist "you@"
    // Zeichen für Zeichen. "beispiel.de" ist im Deutschen, was "example.com" im
    // Englischen ist, und genau das pinnt die Login-Spec §7.2.
    "auth.emailPlaceholder": "name@beispiel.de",
    "auth.password": "Passwort",
    "auth.passwordPlaceholder": "Passwort",
    "auth.passwordHint": "mindestens 12 Zeichen",
    "auth.showPassword": "Passwort anzeigen",
    "auth.hidePassword": "Passwort ausblenden",
    "auth.capsLock": "Feststelltaste ist an",
    "auth.continueWith": "Weiter mit {brand}",
    "auth.orDivider": "oder",
    "auth.legalProtected": "Der Zugang zu dieser Organisation ist beschr\xE4nkt.",
    "auth.legalTerms": "Nutzungsbedingungen",
    "auth.legalPrivacy": "Datenschutz",
    "auth.signIn": "Anmelden",
    "auth.signingIn": "Anmeldung l\xE4uft\u2026",
    "auth.failed": "Das hat nicht geklappt",
    "auth.errCredentials": "Die Anmeldung war nicht m\xF6glich. Pr\xFCfe E-Mail-Adresse und Passwort und versuche es erneut.",
    "auth.errRateLimited": "Zu viele Anmeldeversuche. Warte einen Moment und versuche es erneut.",
    "auth.errUnreachable": "Margince ist nicht erreichbar. Pr\xFCfe deine Verbindung und versuche es erneut.",
    "auth.retry": "Erneut versuchen",
    "auth.noticeSignedOut": "Du wurdest abgemeldet.",
    "auth.noticeSessionExpired": "Deine Sitzung ist abgelaufen. Melde dich erneut an, um fortzufahren.",
    "auth.connectionTitle": "Margince ist nicht erreichbar",
    "auth.connectionBody": "Pr\xFCfe deine Verbindung und versuche es erneut. Besteht das Problem weiter, startet der Server wom\xF6glich gerade neu.",
    "auth.unavailableTitle": "Installation nicht bereit",
    // "Betreiber", nicht "Operator": ein Operator ist im Deutschen ein
    // mathematisches Zeichen oder eine Telefonvermittlung. Und eine Einrichtung
    // wird korrigiert, nicht repariert — repariert werden Geräte.
    "auth.unavailableBody": "Diese Margince-Installation kann dich noch nicht anmelden. Ein Betreiber muss die Einrichtung abschlie\xDFen oder korrigieren.",
    "auth.forgotLink": "Passwort vergessen?",
    "auth.forgotTitle": "Passwort zur\xFCcksetzen",
    // "gibt", nicht "existiert" (Amtsdeutsch), und das Feld will eine Adresse, keine
    // E-Mail — die E-Mail ist die Nachricht. Was unterwegs ist, ist ebenfalls die
    // Nachricht, nicht der Link. Die Existenz des Kontos bleibt offen.
    "auth.forgotSub": "Gib deine E-Mail-Adresse ein. Wenn es dazu ein Konto gibt, schicken wir dir einen Link.",
    "auth.sendResetLink": "Link senden",
    "auth.forgotSentTitle": "Pr\xFCfe dein Postfach",
    "auth.forgotSentBody": "Wenn es zu dieser Adresse ein Konto gibt, ist die E-Mail unterwegs. Der Link l\xE4uft in einer Stunde ab.",
    "auth.resetTitle": "Neues Passwort w\xE4hlen",
    "auth.resetSub": "Dein Link ist g\xFCltig. W\xE4hle ein neues Passwort.",
    "auth.newPassword": "Neues Passwort",
    "auth.setNewPassword": "Neues Passwort speichern",
    // "bereits verwendet", nicht "verbraucht": ein Link wird verwendet, nicht
    // verbraucht wie Kraftstoff.
    "auth.resetFailed": "Dieser Link ist ung\xFCltig, bereits verwendet oder abgelaufen.",
    // "nicht akzeptiert": abgelehnt werden Anträge und Angebote, nicht Passwörter.
    // Ein anderes zu wählen IST der neue Versuch, also entfällt der Nachsatz.
    "auth.resetRejectedPassword": "Dieses Passwort wurde nicht akzeptiert. W\xE4hle ein anderes.",
    // "speichern", nicht "setzen": gesetzt wird eine Variable, und "speichern" ist
    // genau das Verb, das auf dem Button darunter steht. Drei Sätze statt eines
    // Komma-Spleißes zwischen Aussage und Aufforderung.
    "auth.resetServerFailed": "Wir konnten dein neues Passwort gerade nicht speichern. Dein Link bleibt g\xFCltig. Versuche es gleich noch einmal.",
    // Nicht "setze … erneut": das liest sich als "zurücksetzen", und dieser Schritt
    // liegt hinter dem Zurücksetzen.
    "auth.resetRateLimited": "Zu viele Versuche. Warte einen Moment und speichere dein Passwort dann erneut.",
    "auth.requestNewLink": "Neuen Link anfordern",
    "auth.askAdminForNewLink": "Bitte deine Administratorin oder deinen Administrator um einen neuen Passwort-Link.",
    // "geändert", wie im Satz darunter: aktualisiert werden Daten, die veralten.
    "auth.resetDoneTitle": "Passwort ge\xE4ndert",
    // "beendet", nicht "abgemeldet": abmelden tut sich eine Person, eine Sitzung
    // wird beendet.
    "auth.resetDoneBody": "Dein Passwort ist ge\xE4ndert und alle anderen Sitzungen sind beendet. Melde dich mit dem neuen Passwort an.",
    "auth.backToLogin": "Zur\xFCck zur Anmeldung",
    "auth.signOut": "Abmelden",
    "client.back": "Zur\xFCck zu Margince",
    "client.title": "Margince neben deinem Postfach",
    "client.sub": "die Extension-Oberfl\xE4che \u2014 ohne Shell, kennt den Datensatz",
    "client.sender": "Absender",
    "client.lookup": "Nachschlagen",
    "client.open360": "360 \xF6ffnen",
    "client.unknown": "Noch nicht in deinem Workspace.",
    "client.unknownDetail": "Dieser Absender passt zu keinem Kontakt, den du sehen kannst. Von woanders wurde nichts geholt.",
    "client.createLead": "Als Lead erfassen",
    "client.isolation": "spricht nur mit DEINEM Workspace",
    "client.attribution": "Jede Erfassung ist zugeordnet und pr\xFCfbar.",
    "book.title": "Termin buchen",
    "book.sub": "echte Verf\xFCgbarkeit aus dem verbundenen Kalender",
    "book.min15": "15 Min.",
    "book.min30": "30 Min.",
    "book.min60": "60 Min.",
    "book.attendee": "Teilnehmer-E-Mail",
    "book.welcomeBack": "Erkannt: {name}",
    "book.subject": "Termin \xFCber Margince",
    "book.confirmed": "Gebucht. Die Einladung ist unterwegs.",
    "book.failed": "Die Buchung ging nicht durch \u2014 es wurde nichts eingetragen.",
    "book.publicSub": "Slot ausw\xE4hlen \u2014 ganz ohne Konto",
    "book.name": "Dein Name",
    "book.email": "Deine E-Mail",
    "book.consentWording": "Ich bin einverstanden, dass mein Name und meine E-Mail gespeichert werden, um diesen Termin zu vereinbaren und nachzufassen.",
    "prefs.title": "W\xE4hle, was du von uns h\xF6rst",
    "prefs.sub": "Jeder Zweck steht f\xFCr sich \u2014 hier ist nicht alles oder nichts. Transaktionale Nachrichten lassen sich hier nicht abschalten, weil du sie brauchst; alles andere bestimmst du selbst.",
    "prefs.invalidLink": "Dieser Link ist nicht mehr g\xFCltig. Pr\xE4ferenz-Links laufen ab oder k\xF6nnen widerrufen werden \u2014 frag in einer aktuellen E-Mail nach einem neuen.",
    "prefs.rateLimited": "Gerade zu viele Versuche von hier aus. Warte eine Minute und lade neu.",
    "prefs.subscribed": "Abonniert",
    "prefs.notSubscribed": "Nicht abonniert \u2014 du bekommst f\xFCr diesen Zweck nichts",
    "prefs.alwaysOn": "immer an",
    "prefs.lockedWhy": "Transaktional \u2014 von der Abmeldung ausgenommen.",
    "prefs.notSaved": "Noch nicht gespeichert.",
    "prefs.savePending": "Ausstehend: {changes}.",
    "prefs.saveProof": "Wir speichern den genauen Wortlaut, den du gesehen hast, und einen Zeitstempel als Nachweis \u2014 danach gilt er f\xFCr jeden k\xFCnftigen Versand.",
    "prefs.save": "Einstellungen speichern",
    "prefs.discard": "Verwerfen",
    "prefs.partialSave": "Beim Speichern ist etwas schiefgelaufen. Einige deiner Entscheidungen wurden m\xF6glicherweise schon \xFCbernommen \u2014 wir haben deinen aktuellen Stand neu geladen, damit du genau siehst, wo du stehst.",
    "prefs.wordingGeneric": "\u201E{label} senden.\u201C",
    "prefs.wording.marketing_email": "\u201ESchick mir Produkt-Updates und gelegentliche Marketing-E-Mails.\u201C",
    "prefs.wording.events": "\u201ESchick mir Einladungen zu Events und Webinaren.\u201C",
    "prefs.unsubscribeAll": "Von allem Marketing abmelden",
    "prefs.unsubscribeAllHint": "Lieber alle nicht notwendigen Mails auf einmal stoppen? Transaktionale Nachrichten bekommst du weiterhin.",
    "prefs.oneClickDone": "Erledigt \u2014 du bekommst keine Marketing-E-Mails mehr von uns. Das gilt sofort f\xFCr jede Kampagne.",
    "prefs.oneClickAlreadyOff": "Nichts zu tun \u2014 das war bereits abgeschaltet.",
    "prefs.undo": "R\xFCckg\xE4ngig \u2014 Marketing weiter erhalten",
    "prefs.undoExplicit": "Ein erneutes Abonnieren ist eine ausdr\xFCckliche Zustimmung \u2014 wir schalten es nicht stillschweigend wieder ein. Speichere unten, um deine Zustimmung festzuhalten, oder verwirf.",
    "auto.sub": "ein geschlossener Katalog \u2014 Typ w\xE4hlen, Parameter setzen, aktivieren",
    "auto.readOnly": "Nur-Lese-Ansicht \u2014 du hast keine Berechtigung, Automatisierungen zu \xE4ndern.",
    "auto.catalog": "Starter-Bibliothek",
    "auto.catalogSub": "die geschlossene Menge an Automatisierungstypen",
    "auto.instances": "Eingerichtete Automatisierungen",
    "auto.use": "Vorlage verwenden",
    "auto.name": "Name",
    "auto.create": "Anlegen",
    "auto.createdPaused": "Pausiert angelegt \u2014 es l\xE4uft nichts, bis du aktivierst.",
    "auto.enable": "Aktivieren",
    "auto.pause": "Pausieren",
    "auto.delete": "L\xF6schen",
    "auto.statusEnabled": "aktiv",
    "auto.statusPaused": "pausiert",
    "auto.runs.open": "L\xE4ufe",
    "auto.runs.title": "Laufverlauf",
    "auto.runs.filterAll": "Alle",
    "auto.runs.filterFired": "Ausgel\xF6st",
    "auto.runs.filterFailed": "Fehlgeschlagen",
    "auto.runs.filterBlocked": "Blockiert",
    "auto.runs.filterSkipped": "\xDCbersprungen",
    "auto.runs.filterQueued": "Zur Freigabe eingereiht",
    "auto.runs.empty": "Diese Automatisierung wurde noch nicht ausgel\xF6st.",
    "auto.runs.emptyFiltered": "Keine L\xE4ufe mit diesem Ergebnis.",
    "auto.runs.needsApproval": "Freigabe erforderlich",
    "auto.runs.why": "Warum",
    "auto.runs.target": "Ziel",
    "auto.runs.result": "Ergebnis",
    "auto.runs.reason": "Grund",
    "auto.runs.outcomeFired": "ausgel\xF6st",
    "auto.runs.outcomeFailed": "fehlgeschlagen",
    "auto.runs.outcomeBlocked": "blockiert",
    "auto.runs.outcomeSkipped": "\xFCbersprungen",
    "auto.runs.outcomeQueued": "eingereiht",
    "auto.preview.open": "Vorschau",
    "auto.preview.title": "Probelauf \u2013 Reichweite",
    "auto.preview.window": "Zeitfenster",
    "auto.preview.window7": "7 T",
    "auto.preview.window30": "30 T",
    "auto.preview.window90": "90 T",
    "auto.preview.matchesNow": "Treffer jetzt: {n}",
    "auto.preview.wouldFire": "W\xFCrde ausl\xF6sen: ~{n} / {days} T",
    "auto.preview.notComputable": "R\xFCckblickende Sch\xE4tzung nicht m\xF6glich",
    "auto.preview.hidden": "{n} ausgeblendet \u2013 kein Zugriff",
    "auto.preview.explainer": "Ein reiner Probelauf \u2013 es werden keine Datens\xE4tze ge\xE4ndert und nichts gesendet.",
    "strength.title": "Beziehungsst\xE4rke",
    "strength.score": "Score {score}/100",
    "strength.bucket.dormant": "Ruhend",
    "strength.bucket.weak": "Schwach",
    "strength.bucket.warm": "Warm",
    "strength.bucket.strong": "Stark",
    "strength.factor.recency": "Aktualit\xE4t",
    "strength.factor.frequency": "H\xE4ufigkeit",
    "strength.factor.reciprocity": "Reziprozit\xE4t",
    "strength.factor.direction": "Richtung",
    "strength.lastInteraction": "Letzte Interaktion: {when}",
    "strength.none": "Noch keine Interaktionen",
    "strength.inout": "{in} eingehend \xB7 {out} ausgehend (90 Tage)",
    "strength.computedFrom": "Berechnet aus {count} Aktivit\xE4ten",
    // Die Beziehungsgraph-Karten (ADR-0078). Die Kollegen-Stufen sind die von
    // PO-F-3b und unterscheiden sich bewusst von denen der arbeitsbereichsweiten
    // Karte: beide messen Verschiedenes und dürfen nicht vergleichbar wirken.
    "network.title": "Wer kennt diese Person bei uns",
    "network.empty": "Niemand hier hat bisher erfassten Kontakt zu dieser Person.",
    "network.interactions": "{count} Interaktionen (90 Tage)",
    "network.neverSpoken": "Kein erfasster Kontakt",
    "network.bucket.none": "Kein Kontakt",
    "network.bucket.weak": "Schwach",
    "network.bucket.moderate": "Mittel",
    "network.bucket.strong": "Stark",
    "coverage.title": "Abdeckung",
    "coverage.clear": "Nichts markiert \u2014 dieser Deal besteht alle Abdeckungspr\xFCfungen.",
    "coverage.daysSinceTouch": "{days} Tage",
    "coverage.risk.single_threaded_theirs": "Nur ein Kontakt",
    "coverage.risk.single_threaded_ours": "Von einer Person getragen",
    "coverage.risk.coverage_gap": "Kein engagierter F\xFCrsprecher",
    "coverage.risk.champion_left": "F\xFCrsprecher hat gek\xFCndigt",
    "coverage.risk.stakeholder_left": "Stakeholder hat gek\xFCndigt",
    "coverage.risk.going_cold": "Wird kalt",
    "cf.title": "Benutzerdefinierte Felder",
    "cf.formSection": "Benutzerdefinierte Felder",
    "cf.subtitle": "F\xFCge einem vorhandenen Objekt ein einfaches typisiertes Feld hinzu \u2014 zur Laufzeit, ohne Entwickler, ohne Deploy. Neue Objekte und Beziehungen laufen weiterhin \xFCber Code.",
    "cf.object": "Objekt",
    "cf.obj.deal": "Deal",
    "cf.obj.organization": "Firma",
    "cf.obj.person": "Kontakt",
    "cf.obj.lead": "Lead",
    "cf.onObject": "Benutzerdefinierte Felder auf {object}",
    "cf.coreExcluded": "Kernfelder werden nicht angezeigt \u2014 sie sind hier nicht bearbeitbar",
    "cf.col.field": "Feld",
    "cf.col.type": "Typ",
    "cf.col.addedBy": "Hinzugef\xFCgt von",
    "cf.addedByYou": "Du",
    "cf.addedByAdmin": "Admin",
    "cf.empty.deal": "Noch keine benutzerdefinierten Felder auf Deal. F\xFCge unten eines hinzu, wenn du etwas erfasst, das wir nicht mitgeliefert haben.",
    "cf.empty.organization": "Noch keine benutzerdefinierten Felder auf Firma. F\xFCge unten eines hinzu, wenn du etwas erfasst, das wir nicht mitgeliefert haben.",
    "cf.empty.person": "Noch keine benutzerdefinierten Felder auf Kontakt. Die Kernfelder decken den Kontaktdatensatz ab; f\xFCge unten eines hinzu, wenn du mehr erfasst.",
    "cf.empty.lead": "Noch keine benutzerdefinierten Felder auf Lead. Ein Feld, das du hier hinzuf\xFCgst, erscheint auch, sobald ein Lead zu einem Kontakt bef\xF6rdert wird.",
    "cf.type.text": "Text",
    "cf.type.number": "Zahl",
    "cf.type.date": "Datum",
    "cf.type.currency": "W\xE4hrung",
    "cf.type.picklist": "Auswahlliste",
    "cf.type.boolean": "Ja / Nein",
    "cf.builder.addTo": "Feld zu {object} hinzuf\xFCgen",
    "cf.builder.noCode": "ohne Code",
    "cf.builder.intro": "Ein neues Feld ist eine echte Spalte auf der bestehenden Tabelle \u2014 es filtert, erscheint in Berichten, Exporten und in der API wie jedes Kernfeld. Es ist kein neues Objekt.",
    "cf.label": "Bezeichnung",
    "cf.apiKey": "API-Schl\xFCssel",
    "cf.apiKeyHint": "Automatisch abgeleitet, unver\xE4nderlich sobald live. Mit cf_ pr\xE4fixiert, damit er nie mit einem Kernfeld kollidiert.",
    "cf.typeLabel": "Typ",
    "cf.currencyCode": "W\xE4hrungscode",
    "cf.currencyHint": "Dreibuchstabiger ISO-4217-Code (z. B. EUR, USD). Geld wird auf den Cent genau gespeichert.",
    "cf.options": "Optionen",
    "cf.addOption": "Option hinzuf\xFCgen",
    "cf.removeOption": "Option entfernen",
    "cf.optionPlaceholder": "Optionsbezeichnung",
    "cf.lastOptionBlocked": "Eine Auswahlliste braucht mindestens eine Option",
    "cf.gate.title": "Ein Feld hinzuzuf\xFCgen ist best\xE4tigungspflichtig.",
    "cf.gate.body": "Bei Best\xE4tigung wird es zu einer Live-Spalte auf jedem {object} \u2014 auf der 360, in Suche & Filtern, Listen, Export und der API. Das Hinzuf\xFCgen wird im Audit-Trail festgehalten.",
    "cf.refuse.title": "Das sieht nach einem neuen Objekt oder einer Beziehung aus, nicht nach einem Feld.",
    "cf.refuse.body": "Dieser Builder f\xFCgt nur einfache Felder zu bestehenden Datens\xE4tzen hinzu. Ein neues Objekt, eine Verkn\xFCpfung zwischen Objekten oder ein berechneter Roll-up ist eine strukturelle \xC4nderung \u2014 sie kommt als gepr\xFCfte \xC4nderung an Margince in einer neuen Version, gemacht von Menschen, nicht vom Produkt, das seinen eigenen Code bearbeitet.",
    "cf.refuse.route": "Leite es \xFCber den Entwicklungsweg \u2014 deine eigenen Entwickler, einen Implementierungspartner oder Gradion-Services.",
    "cf.confirm": "Best\xE4tigen & Feld hinzuf\xFCgen",
    "cf.reset": "Zur\xFCcksetzen",
    "cf.writing": "wird geschrieben\u2026",
    "cf.added": 'Feld "{label}" hinzugef\xFCgt \u2014 live auf 360, Filtern, Export & API',
    "cf.edit": "Bezeichnung bearbeiten",
    "cf.archive": "Feld archivieren",
    "cf.archived": '"{label}" archiviert \u2014 aus neuen Datens\xE4tzen ausgeblendet, in Audit & Historie behalten (umkehrbar)',
    "cf.renamePrompt": "Neue Bezeichnung",
    "cf.renamed": 'Umbenannt in "{label}"',
    "cf.audit.title": "Letzte Feld\xE4nderungen",
    "cf.audit.empty": "Noch keine \xC4nderungen an benutzerdefinierten Feldern.",
    "cf.audit.loading": "Aktuelle \xC4nderungen werden geladen\u2026",
    "cf.audit.error": "Letzte \xC4nderungen konnten nicht geladen werden \u2014 bitte kurz erneut versuchen.",
    "cf.audit.footer": "Jedes Hinzuf\xFCgen / Bearbeiten / Archivieren wird dauerhaft im Audit-Log festgehalten.",
    "cf.noPermission": "Du hast nur Lesezugriff auf benutzerdefinierte Felder \u2014 der Builder sowie die Bearbeiten- und Archivieren-Steuerelemente sind deaktiviert.",
    "cf.retired": "Archiviert",
    "cf.propagate.title": "Wo ein neues Feld auftaucht",
    "cf.propagate.360": "In der 360-Ansicht des Datensatzes",
    "cf.propagate.filters": "In Suche & Filtern",
    "cf.propagate.list": "Als Listen-/Berichtsspalte",
    "cf.propagate.export": "Im CSV-Export",
    "cf.propagate.api": "In der \xF6ffentlichen REST-/MCP-API",
    "nav.customFields": "Benutzerdefinierte Felder",
    "settings.customFields": "Benutzerdefinierte Felder",
    "settings.customFieldsSub": "F\xFCge einem Kernobjekt ein typisiertes Feld hinzu \u2014 ohne Code, ohne Deploy.",
    "settings.openCustomFields": "Benutzerdefinierte Felder \xF6ffnen",
    "settings.tab.account": "Konto",
    "settings.tab.company": "Firmenkontext",
    "settings.tab.ai": "KI & Autonomie",
    "settings.tab.data": "Datenmodell",
    "settings.tab.catalog": "Katalog",
    "settings.tab.rates": "Kurse & Kosten",
    "settings.tab.privacy": "Datenschutz & Einwilligung",
    "settings.tab.audit": "Audit-Log",
    "settings.tab.voice": "Voice DNA",
    "settings.tab.integrations": "Integrationen",
    "settings.tab.overlay": "Overlay",
    "settings.group.you": "Pers\xF6nlich",
    "settings.group.org": "Organisation",
    "settings.rates.fxTitle": "W\xE4hrungskurse",
    "settings.rates.fxIntro": "Wechselkurse, die Fremdw\xE4hrungsbetr\xE4ge in deine Basisw\xE4hrung umrechnen. Neue Kurse gelten ab heute oder sp\xE4ter; vergangene Kurse werden nie ge\xE4ndert.",
    "settings.rates.fxAdd": "Kurs setzen",
    "settings.rates.fxEmpty": "Noch keine W\xE4hrungskurse.",
    "settings.rates.fxModalTitle": "W\xE4hrungskurs setzen",
    "settings.rates.rateToBase": "Kurs (zur Basisw\xE4hrung)",
    "settings.rates.modelTitle": "KI-Modellkosten",
    "settings.rates.modelIntro": "Preise je Modell in USD pro 1 Mio. Token zur Sch\xE4tzung der KI-Kosten. Nur zur Transparenz \u2014 Preise \xE4ndern das Modell-Routing nie.",
    "settings.rates.modelAdd": "Modellpreis hinzuf\xFCgen",
    "settings.rates.modelEmpty": "Noch keine Modellpreise.",
    "settings.rates.modelModalTitle": "Modellpreis setzen",
    "settings.rates.setRate": "Speichern",
    "settings.rates.refresh": "Von Quellen aktualisieren",
    "settings.rates.refreshEnqueued": "Aktualisierung angefordert \u2014 etwaige Vorschl\xE4ge erscheinen im Posteingang.",
    "settings.rates.colFrom": "Von",
    "settings.rates.colRate": "Kurs (\u2192{base})",
    "settings.rates.colEffective": "G\xFCltig ab",
    "settings.rates.colProvider": "Anbieter",
    "settings.rates.colModel": "Modell",
    "settings.rates.colInput": "Eingabe $/M",
    "settings.rates.colOutput": "Ausgabe $/M",
    "settings.rates.colCacheRead": "Cache-Lesen $/M",
    "settings.rates.colCacheWrite": "Cache-Schreiben $/M",
    "settings.voice.title": "Voice DNA",
    "settings.voice.intro": "Deine pers\xF6nliche Schreibstimme. Sie pr\xE4gt Entw\xFCrfe, die f\xFCr dich gemacht werden, bleibt privat und lernt nur aus Quellen, die du hinzuf\xFCgst.",
    "settings.voice.emptyTitle": "Noch keine Voice DNA",
    "settings.voice.emptyBody": "F\xFCg unten ein paar Schreibproben hinzu und bau deine Voice DNA \u2014 oder mach es beim Onboarding.",
    "settings.voice.status.collecting": "Sammelt",
    "settings.voice.status.ready": "Bereit",
    "settings.voice.status.stale": "Neuaufbau n\xF6tig",
    "settings.voice.bandThin": "d\xFCnn",
    "settings.voice.bandGood": "gut",
    "settings.voice.bandRich": "dicht",
    "settings.voice.bandSharp": "scharf",
    "settings.voice.version": "Version {n}",
    "settings.voice.derivedLabel": "Deine abgeleitete Stimme",
    "settings.voice.derivedEmpty": "Noch nicht gebaut \u2014 f\xFCg Proben hinzu und bau, um deine abgeleitete Stimme zu sehen.",
    "settings.voice.personalityLabel": "Deine Vorgaben",
    "settings.voice.personalityPlaceholder": "Notizen dazu, wie du klingen willst \u2014 genau so behalten, wie du sie schreibst; das Modell \xFCberschreibt das nie.",
    "settings.voice.savePreferences": "Vorgaben speichern",
    "settings.voice.corpusLabel": "Schreibproben",
    "settings.voice.meter": "{count} von {target} W\xF6rtern",
    "settings.voice.register.email": "E-Mail",
    "settings.voice.register.social": "Social",
    "settings.voice.register.long_form": "Langform",
    "settings.voice.register.spoken": "gesprochen",
    "settings.voice.register.general": "allgemein",
    "settings.voice.bandDrop": "Das Entfernen stuft deine Stimme von {from} auf {to} zur\xFCck. Zum Best\xE4tigen Entfernen erneut ausl\xF6sen.",
    "voice.insights.avoidLabel": "Was deine Stimme vermeidet",
    "voice.insights.voiceScore": "Stimm-Treffer {pct}%",
    "voice.insights.next.addTranscript": "F\xFCge ein Gespr\xE4chs- oder Meeting-Transkript hinzu \u2014 gesprochene Worte sind dein st\xE4rkstes Signal.",
    "voice.insights.next.addEmail": "F\xFCge gesendete E-Mails hinzu \u2014 sie sind die wichtigste Quelle daf\xFCr, wie du beruflich schreibst.",
    "voice.insights.next.addWords": "F\xFCge etwa {count} weitere W\xF6rter hinzu, um das scharfe Band zu erreichen.",
    "voice.insights.next.atTarget": "Dein Korpus ist am Ziel; halte ihn mit gelegentlichen neuen Texten frisch.",
    "voice.status.active": "aktiv",
    "voice.status.candidate": "wartet auf Pr\xFCfung",
    "voice.status.superseded": "abgel\xF6st",
    "voice.status.rejected": "abgelehnt",
    "voice.classification.routine": "routinem\xE4\xDFige \xC4nderung",
    "voice.classification.material": "wesentliche \xC4nderung",
    "voice.outcome.autoActivated": "automatisch aktiviert",
    "voice.outcome.reviewRequired": "Pr\xFCfung erforderlich",
    "voice.outcome.manuallyActivated": "von dir aktiviert",
    "voice.outcome.rejected": "abgelehnt",
    "voice.outcome.rollback": "wiederhergestellt",
    "voice.history.versionRow": "v{n} \xB7",
    "voice.history.loadMore": "\xC4ltere Eintr\xE4ge anzeigen",
    "voice.insights.provenance": "Aus deinem Korpus gebaut \xB7 v{n}",
    "voice.insights.statWords": "W\xF6rter: {count}",
    "voice.insights.statSources": "Quellen: {count}",
    "voice.insights.statSentence": "\u2248{count} W\xF6rter pro Satz",
    "voice.insights.thinkingLabel": "Wie du denkst",
    "voice.insights.movesLabel": "Deine Signature Moves \u2014 in deinen eigenen Worten",
    "voice.insights.samplesLabel": "Beispielentw\xFCrfe in deiner Stimme",
    "voice.insights.draftOnly": "nur Entwurf \u2014 wird nie gesendet",
    "voice.insights.disclosure": "KI-gest\xFCtzte Entw\xFCrfe; jeder Versand bleibt eine menschliche Entscheidung.",
    "voice.insights.nextBestLabel": "So wird sie besser:",
    "voice.candidate.title": "Eine neue Stimmen-Version (v{n}) wartet auf deine Pr\xFCfung.",
    "voice.candidate.apply": "Diese Version verwenden",
    "voice.candidate.reject": "Meine aktuelle Stimme behalten",
    "voice.history.label": "Versionen und Lernen",
    "voice.history.empty": "Noch keine Versionen \u2014 baue zuerst deine Stimme.",
    "voice.history.deltasLabel": "Was sich ge\xE4ndert hat",
    "voice.history.deltaRow": "v{from} \u2192 v{to}",
    "voice.history.learning": "Lernt kontinuierlich \u2014 erstellte Entw\xFCrfe: {drafted} \xB7 vor dem Senden bearbeitet: {edited} \xB7 abgelehnt: {rejected}.",
    "voice.history.rollback": "Version {n} wiederherstellen",
    "settings.voice.corpusEmpty": "Noch keine Proben.",
    "settings.voice.excluded": "ausgeschlossen",
    "settings.voice.removeSource": "Probe entfernen",
    "settings.voice.pastedLabel": "Eingef\xFCgter Text",
    "settings.voice.addPlaceholder": "F\xFCg eine E-Mail, einen Post oder etwas Geschriebenes ein\u2026",
    "settings.voice.addSource": "Probe hinzuf\xFCgen",
    "settings.voice.addFirstLabel": "Deine erste Schreibprobe",
    "settings.voice.addFirstCta": "Hinzuf\xFCgen und Voice DNA starten",
    "settings.voice.buildsTitle": "Builds",
    "settings.voice.building": "Baue\u2026",
    "settings.voice.rebuild": "Voice DNA neu bauen",
    "settings.voice.buildNeedsWords": "Noch etwa {n} W\xF6rter, dann kann ich deine erste Voice DNA bauen. Darunter liegt zu wenig von deinem Schreiben vor, um ehrlich etwas daraus zu lernen.",
    "settings.voice.buildProvisional": "Genug, um daraus zu bauen. Etwa {n} W\xF6rter mehr geben dem Build ein vollst\xE4ndigeres Bild davon, wie du schreibst.",
    "settings.voice.buildStatus.succeeded": "Voice DNA aktualisiert.",
    "settings.voice.buildStatus.failed": "Der Aufbau ist nicht fertig geworden \u2014 versuch es noch mal.",
    "settings.voice.buildStatus.deferred": "In der Warteschlange \u2014 sie wird gleich fertig und aktualisiert sich automatisch.",
    "settings.voice.buildStatus.pending": "Wird noch gebaut \u2014 das kann einen Moment dauern; es aktualisiert sich hier, sobald es fertig ist.",
    "settings.tab.extensions": "Erweiterungen",
    "extAccess.title": "Erweiterungen & Zugriff",
    "extAccess.sub": "Was jede zusammengesetzte Erweiterungseinheit in diese Installation eingebracht hat und welche Rolle sie nutzen darf. Nur f\xFCr Admins.",
    "extAccess.adminOnly": "Der Erweiterungszugriff steht nur Admins offen.",
    "extAccess.readOnly": "Ihr Sitzplatz liest diese Seite. Eine Berechtigung zu \xE4ndern erfordert einen vollen Sitzplatz.",
    "extAccess.empty": "In diese Installation ist keine Erweiterungseinheit eingebunden.",
    "extAccess.version": "Version {version}",
    "extAccess.openUnit": "Seite {name} \xF6ffnen",
    "extAccess.noPage": "{name} ist in die API eingebunden, aber dieser Build der App hat keine Seite daf\xFCr \u2014 die App ist vermutlich \xE4lter als der Server.",
    "extAccess.brings.heading": "Was diese Einheit mitbringt",
    "extAccess.brings.objects": "Berechtigungsobjekte",
    "extAccess.brings.routes": "Routen",
    "extAccess.brings.jobs": "Hintergrundjobs",
    "extAccess.brings.none": "Keine",
    "extAccess.grants.heading": "Wer sie nutzen darf",
    "extAccess.noObjects": "Diese Einheit registriert keine Berechtigungsobjekte \u2014 es gibt nichts zu vergeben.",
    "extAccess.roleColumn": "Rolle",
    "extAccess.action.read": "Lesen",
    "extAccess.action.create": "Anlegen",
    "extAccess.action.update": "\xC4ndern",
    "extAccess.action.delete": "L\xF6schen",
    "extAccess.matrixCaption": "Wer darf was mit {object}",
    "extAccess.cell": "{role} darf {object} {action}",
    "extAccess.versionSkew": "Jemand anderes hat diese Rolle ge\xE4ndert, w\xE4hrend Sie sie ansahen \u2014 Ihre \xC4nderung wurde nicht \xFCbernommen. Oben stehen jetzt die aktuellen Berechtigungen; nehmen Sie die \xC4nderung erneut vor, wenn Sie sie weiterhin wollen.",
    "extAccess.systemRole": "Eingebaute Rolle",
    "extAccess.nobodyReads": "Keine Rolle darf {object} lesen \u2014 jedes Mitglied sieht dort eine leere Seite, wo diese Erweiterung stehen sollte. Vergeben Sie unten mindestens einer Rolle das Leserecht.",
    "settings.tab.users": "Nutzer & Rollen",
    "users.title": "Nutzer & Rollen",
    "users.sub": "Mitglieder einladen, Rollen setzen und Zugriff deaktivieren. Nur f\xFCr Admins.",
    "users.empty": "Noch keine Mitglieder.",
    "users.adminOnly": "Mitglieder verwalten k\xF6nnen nur Admins.",
    "users.inviteTitle": "Mitglied einladen",
    "users.inviteSub": "Jemanden zu dieser Installation hinzuf\xFCgen und die Rolle w\xE4hlen, mit der sie oder er startet.",
    "users.membersTitle": "Mitglieder",
    "users.membersSub": "Alle mit einem Platz in dieser Installation, deaktivierte Konten eingeschlossen.",
    "users.memberCount.one": "{count} Mitglied",
    "users.memberCount.other": "{count} Mitglieder",
    "users.emailLabel": "E-Mail des neuen Mitglieds",
    "users.nameLabel": "Vollst\xE4ndiger Name des neuen Mitglieds",
    "users.emailPlaceholder": "name@firma.de",
    "users.namePlaceholder": "Vollst\xE4ndiger Name",
    "users.deactivateConfirmTitle": "{name} deaktivieren?",
    "users.deactivateConfirmBody": "Die Person wird \xFCberall abgemeldet und ihre Agent-P\xE4sse werden sofort widerrufen. Du kannst sie sp\xE4ter reaktivieren, aber sie muss sich dann neu anmelden.",
    "users.deactivateAgentConfirmBody": "Das ist die Agent-Identit\xE4t dieses Arbeitsbereichs. Wird sie deaktiviert, laufen alle Jobs ohne Person dahinter nicht mehr \u2014 Erweiterungen eingeschlossen \u2014 bis du sie reaktivierst. Kein Mensch verliert Zugriff: Sie meldet sich nirgends an.",
    "users.agentSeat": "Agent",
    "users.agentSeatRole": "Handelt mit einem Pass, nicht mit einer Rolle",
    "users.roleLabel": "Rolle f\xFCr das neue Mitglied",
    "users.invite": "Einladen",
    "users.setRole": "Rolle setzen\u2026",
    "users.setRoleFor": "Rolle f\xFCr {name} setzen",
    "users.rolesHeld": "Hat {roles}. Eine auszuw\xE4hlen ersetzt alle",
    "users.deactivate": "Deaktivieren",
    "users.reactivate": "Reaktivieren",
    "users.status.active": "Aktiv",
    "users.status.deactivated": "Deaktiviert",
    "users.status.suspended": "Gesperrt",
    "users.role.admin": "Admin",
    "users.role.manager": "Manager",
    "users.role.rep": "Rep",
    "users.role.read_only": "Nur Lesen",
    "users.role.ops": "Ops",
    "users.link.action": "Passwort-Link erstellen",
    "users.link.title": "Passwort-Link f\xFCr {name}",
    "users.link.pending": "Link wird erstellt\u2026",
    "users.link.body": "Sende diesen Link \xFCber einen vertrauensw\xFCrdigen Kanal an das Mitglied. Er funktioniert einmal und wird nur jetzt angezeigt. Nach dem Schlie\xDFen kannst du in der Mitgliederzeile einen neuen erstellen.",
    "users.link.urlLabel": "Passwort-Link",
    "users.link.copy": "Link kopieren",
    "users.link.copied": "Kopiert",
    "users.link.copyFailed": "Automatisches Kopieren nicht m\xF6glich. Markiere den Link und kopiere ihn.",
    "users.link.expires": "G\xFCltig bis {when}.",
    "users.link.failed": "Das Mitglied wurde angelegt, der Link jedoch nicht. Ohne Link kann es sich nicht anmelden.",
    "users.link.offline": "Server nicht erreichbar. Pr\xFCfe deine Verbindung und versuche es erneut.",
    "users.link.retry": "Erneut versuchen",
    "users.link.done": "Fertig",
    "settings.companyKicker": "Firmenwissen",
    "settings.companyTitle": "Was Margince \xFCber dein Unternehmen wei\xDF",
    "settings.companySub": "Halte den gemeinsamen Gesch\xE4ftskontext f\xFCr Entw\xFCrfe, Angebote, Suche und gesteuerte Agenten aktuell. Jede Aussage bleibt mit Quelle und Urheber verbunden.",
    "settings.companyTrust": "Nur best\xE4tigtes Wissen \u2014 Website-Texte werden nie zu Anweisungen.",
    "settings.companyConfirmed": "best\xE4tigte Aussagen",
    "settings.companyWebsite": "\xD6ffentliche Unternehmenswebsite",
    "settings.companyWebsiteRequired": "F\xFCge vor der Aktualisierung eine Unternehmenswebsite hinzu.",
    "settings.companyRefresh": "Von Website aktualisieren",
    "settings.companyEssentials": "Die drei Grundlagen",
    "settings.companyPositioning": "Positionierung, K\xE4ufer und Vertrieb",
    "settings.companyIdentity": "Identit\xE4t und rechtliche Angaben",
    "settings.companyViewSource": "Quelle ansehen",
    "settings.companySave": "Firmenkontext speichern",
    "settings.companySaved": "Gespeichert",
    "settings.companyRefreshUnreadable": "Wir haben den Stand dieses Website-Lesevorgangs verloren. Starte die Aktualisierung erneut.",
    "settings.companyRefreshStale": "Der Website-Vorschlag hat sich ge\xE4ndert. Pr\xFCfe den neuen Vergleich vor dem \xDCbernehmen.",
    "settings.companyRefreshReview": "Website-Vergleich",
    "settings.companyRefreshReady": "\xC4nderungen pr\xFCfen",
    "settings.companyRefreshReading": "Website wird gelesen und belegt\u2026",
    "settings.companyCoverage": "Seitenabdeckung",
    "settings.companyResolveAll": "W\xE4hle f\xFCr jeden Konflikt mit menschlichen Angaben eine Entscheidung.",
    "settings.companyApplyRefresh": "Ausgew\xE4hlte \xC4nderungen \xFCbernehmen",
    "settings.companySelectChange": "\xC4nderung \u201E{field}\u201C ausw\xE4hlen",
    "settings.companyCurrent": "Aktuell best\xE4tigter Wert",
    "settings.companyWebsiteProposal": "Website-Vorschlag",
    "settings.companyClass.new": "Neu",
    "settings.companyClass.machine_change": "Website ge\xE4ndert",
    "settings.companyClass.human_conflict": "Entscheidung n\xF6tig",
    "settings.companyClass.unchanged": "Unver\xE4ndert",
    "settings.companyResolution.keep_current": "Aktuellen Wert behalten",
    "settings.companyResolution.accept_proposal": "Website \xFCbernehmen",
    "settings.companyResolution.use_value": "Meinen bearbeiteten Wert nutzen",
    "settings.companyManualKicker": "Private, manuelle Einrichtung",
    "settings.companyManualTitle": "Gib Margince die Grundlagen",
    "settings.companyManualSub": "Das Lesen der Website ist in dieser Rollout-Stufe nicht aktiviert. Diese drei Antworten reichen f\xFCr einen n\xFCtzlichen Firmenkontext \u2014 ohne Modellaufruf und ohne externe Anfrage.",
    "settings.companyCreateWorkspace": "Firmenkontext erstellen",
    "product.title": "Produkte",
    "product.settingsSub": "Rate-Card-Eintr\xE4ge, auf deren Grundlage Angebotspositionen einen Snapshot erstellen.",
    "product.open": "Produkte \xF6ffnen",
    "product.new": "Neues Produkt",
    "product.edit": "Produkt bearbeiten",
    "product.archive": "Produkt archivieren",
    "product.archiveConfirm": "Dieses Produkt archivieren? Bestehende Angebotszeilen behalten ihren Snapshot.",
    "product.name": "Name",
    "product.sku": "SKU",
    "product.description": "Beschreibung",
    "product.unit": "Einheit",
    "product.unitPrice": "St\xFCckpreis",
    "product.currency": "W\xE4hrung",
    "product.taxRate": "Standard-Steuersatz %",
    "product.active": "Aktiv",
    "product.activeFilter": "Nur aktive",
    "product.activeFilterAll": "Alle",
    "product.inactive": "Inaktiv",
    "product.archived": "Archiviert",
    "product.sortName": "Name",
    "product.sortCreated": "Neueste",
    "product.empty": "Noch keine Produkte.",
    "template.title": "Angebotsvorlagen",
    "template.settingsSub": "Markenkonforme DE/EN-PDF-Layouts f\xFCr Angebote.",
    "template.open": "Angebotsvorlagen \xF6ffnen",
    "template.new": "Neue Vorlage",
    "template.edit": "Vorlage bearbeiten",
    "template.archive": "Vorlage archivieren",
    "template.archiveConfirm": "Diese Vorlage archivieren? Angebote, die sie referenzieren, fallen auf die Standardvorlage der Sprache zur\xFCck.",
    "template.name": "Name",
    "template.locale": "Sprache",
    "template.isDefault": "Standard f\xFCr Sprache",
    "template.header": "Kopftext",
    "template.footer": "Fu\xDFtext",
    "template.localeFilter": "Sprache",
    "template.localeFilterAll": "Alle Sprachen",
    "template.localeDE": "Deutsch (DE)",
    "template.localeEN": "Englisch (US)",
    "template.sortName": "Name",
    "template.empty": "Noch keine Angebotsvorlagen.",
    "tools.title": "Agenten-Werkzeuge",
    "tools.sub": "Die geregelte Oberfl\xE4che, die ein Passport aufrufen kann \u2014 dieselbe Liste, die ein MCP-Client sieht.",
    "tools.col.tool": "Werkzeug",
    "tools.col.verb": "Aktion",
    "tools.col.scope": "Bereich",
    "tools.col.tier": "Stufe",
    "tools.col.egress": "Ausgang",
    "tools.egress": "verl\xE4sst den Workspace",
    "tools.scopeAll": "Alle Passports",
    "tools.scopedTo": "Erreichbar durch {label}",
    "tools.unreachable": "Bereich nicht gew\xE4hrt",
    "aiusage.title": "KI-Nutzung & Budget",
    "aiusage.sub": "Ihre eigene Rechnung sichtbar \u2014 nach Aufgabe und Stufe, in Tokens.",
    "aiusage.budget": "{spent} von {budget} Tokens \xB7 {pct}%",
    "aiusage.budgetMeter": "Verbrauchtes Monats-Tokenbudget",
    "aiusage.band.normal": "normal",
    "aiusage.band.degraded": "Sparmodus",
    "aiusage.band.queued": "Budget erreicht \u2014 Hintergrund-KI wartet",
    "aiusage.band.unknown": "Unbekannter Budgetstatus",
    "aiusage.col.task": "Aufgabe",
    "aiusage.col.tier": "Stufe",
    "aiusage.col.calls": "Aufrufe",
    "aiusage.col.cached": "Aus Cache",
    "aiusage.col.tokensIn": "Tokens ein",
    "aiusage.col.tokensOut": "Tokens aus",
    "aiusage.col.cost": "Gesch\xE4tzte Kosten",
    "aiusage.costNote": "Kosten sind Sch\xE4tzungen zu den konfigurierten Tarifen.",
    "aiusage.days.show": "Tage anzeigen",
    "aiusage.days.hide": "Tage ausblenden",
    "aiusage.empty": "Keine KI-Aufrufe in diesem Zeitraum.",
    "aiusage.prevMonth": "Vorheriger Monat",
    "aiusage.nextMonth": "N\xE4chster Monat",
    "aibanner.degraded": "KI l\xE4uft im Sparmodus.",
    "aibanner.queued": "KI-Budget erreicht \u2014 Hintergrund-KI wartet.",
    "aibanner.unknown": "Der KI-Budgetstatus ist unbekannt.",
    "aibanner.link": "Nutzung anzeigen",
    "aibanner.dismiss": "Schlie\xDFen",
    "aicalls.title": "KI-Aufrufprotokoll",
    "aicalls.sub": "Jeder Modellaufruf \u2014 Routing, Tokens, Wiederholungen und erfasste Nutzdaten.",
    "aicalls.col.when": "Zeitpunkt",
    "aicalls.col.task": "Aufgabe",
    "aicalls.col.model": "Modell",
    "aicalls.col.tokens": "Tokens",
    "aicalls.col.latency": "Latenz",
    "aicalls.ms": "{value} ms",
    "aicalls.badge.cacheHit": "Cache-Treffer",
    "aicalls.badge.degraded": "reduziert",
    "aicalls.badge.retries": "Wiederholung \xD7{count}",
    "aicalls.filter.all": "Alle Aufgaben",
    "aicalls.loadMore": "Mehr laden",
    "aicalls.empty": "Noch keine KI-Aufrufe aufgezeichnet.",
    "aicalls.detail.identity": "{served} \xFCber {provider} bereitgestellt (konfiguriert: {configured})",
    "aicalls.detail.source": "Quelle der Modellidentit\xE4t: {source}",
    "aicalls.detail.context": "Eingebetteter Kontext: {scopes}",
    "aicalls.detail.contextNone": "Kein Unternehmenskontext eingebettet",
    "aicalls.detail.attempts": "Versuche",
    "aicalls.detail.request": "Anfrage-Nutzdaten",
    "aicalls.detail.response": "Antwort-Nutzdaten",
    "aicalls.payload.off": "Nutzdatenerfassung ist aus \u2014 ai.capture_payloads: true in margince.yaml aktiviert die Aufzeichnung von Anfrage und Antwort.",
    "aicalls.payload.none": "F\xFCr diesen Aufruf wurden keine Nutzdaten erfasst.",
    "aiexport.button": "Als Zertifizierungsszenario exportieren",
    "aiexport.title": "Lauf als Zertifizierungsszenario exportieren",
    "aiexport.nameLabel": "Szenarioname",
    "aiexport.checklist": "Geheimnisse wurden bei der Erfassung entfernt. Personenbezogene Daten NICHT \u2014 pr\xFCfen und entfernen Sie PII und ersetzen Sie anschlie\xDFend sanitized_by, bevor Sie die Datei in den Korpus \xFCbernehmen.",
    "aiexport.copy": "YAML kopieren",
    "aiexport.copied": "Kopiert",
    "aiexport.download": ".yaml herunterladen",
    "aiexport.copyFailed": "Kopieren fehlgeschlagen \u2014 Vorschau verwenden oder Datei herunterladen.",
    "aiexport.close": "Schlie\xDFen",
    "aiexport.previewLabel": "Szenariovorschau",
    "aiexport.responseLabel": "Modellantwort",
    "countdown.minutesSeconds": "{minutes}m {seconds}s",
    "countdown.expired": "Abgelaufen",
    // Quotas & Zielerreichung (RD-T06): menschlich gesetzte Umsatzziele mit
    // serverseitig berechneter Zielerreichung, im Reports-Segment „Quotas“.
    "quotas.tab": "Quotas",
    "quotas.sub": "Umsatzziele \u2014 menschlich gesetzt, Zielerreichung berechnet",
    "quotas.role.owner": "Individuelle Quota",
    "quotas.role.team": "Team-Quota",
    "quotas.periodRange": "{start} \u2013 {end}",
    "quotas.empty.title": "Keine Quota gesetzt",
    "quotas.empty.body": "Eine Quota ist ein Ziel, das ein Mensch setzt \u2014 Inhaber oder Team, Zeitraum, Betrag. Wir raten es nicht. Setzen Sie ein Ziel, um die Zielerreichung aus gewonnenen Deals zu verfolgen.",
    "quotas.empty.cta": "Ziel setzen",
    "quotas.attained": "erreicht",
    "quotas.closedWon": "Gewonnen in diesem Zeitraum",
    "quotas.target": "Ziel",
    "quotas.gap": "Abstand zum Ziel",
    "quotas.baseCurrencyNote": "Betr\xE4ge in der Basisw\xE4hrung des Workspace ({currency}).",
    "quotas.pace.ahead": "Vor dem Plan \u2014 {pct}% erreicht bei {pace}% des Zeitraums.",
    "quotas.pace.behind": "Hinter dem Plan \u2014 {pct}% erreicht bei {pace}% des Zeitraums.",
    "quotas.pace.met": "Ziel erreicht \u2014 {pct}% erreicht.",
    "quotas.computed": "serverseitig berechnet",
    "quotas.contributing.title": "Was zur Zielerreichung z\xE4hlt",
    "quotas.contributing.subtitle": "gewonnene Deals \xB7 Basiswert im Zeitraum",
    "quotas.contributing.deal": "Deal",
    "quotas.contributing.amount": "Gez\xE4hlter Betrag",
    "quotas.contributing.total": "Gez\xE4hlte Summe",
    "quotas.contributing.caption": "Basisw\xE4hrung \xB7 offene / verlorene / ausgeschlossene Deals ausgenommen",
    "quotas.explain.formula": "Zielerreichung = \u03A3(Basiswert gewonnener Deals) \xF7 Ziel, auf den Cent",
    "quotas.explain.closedWon": "gewonnen = {sum} ({count} Deals im Zeitraum)",
    "quotas.explain.target": "Ziel = {target} (menschlich gesetzt)",
    "quotas.explain.result": "Zielerreichung = {sum} \xF7 {target} = {pct}%",
    "quotas.explain.exclusions": "offene / verlorene / ausgeschlossene Deals ausgenommen; nur sauberer Kern",
    "quotas.scopeNote.title": "Was diese Quota bewusst ist",
    "quotas.scopeNote.flag": "gekennzeichnet, nicht verborgen",
    "quotas.scopeNote.body": "Das Ziel ist menschlich gesetzt \u2014 die KI erfindet keine Quota-Zahl. Die Zielerreichung wird aus dem Basiswert gewonnener Deals berechnet und ist vollst\xE4ndig auditierbar. Es gibt kein KI-gesetztes Ziel, kein Forecast-zu-Quota und keine Provisions-Engine.",
    "quotas.target.title": "Ziel des Zeitraums",
    "quotas.target.new": "Ziel setzen",
    "quotas.target.edit": "Ziel bearbeiten",
    "quotas.target.save": "Ziel speichern",
    "quotas.target.note": "Das Bearbeiten schreibt einen menschlich getippten Wert und protokolliert die \xC4nderung. Die Zielerreichung wird neu berechnet.",
    "quotas.target.sideFixed": "Die Inhaber-/Team-Seite einer Quota ist fest \u2014 zum Wechseln archivieren und neu anlegen.",
    "quotas.side.label": "Zugewiesen an",
    "quotas.side.owner": "Inhaber",
    "quotas.side.team": "Team",
    "quotas.owner": "Inhaber",
    "quotas.team": "Team",
    "quotas.pickOwner": "Inhaber ausw\xE4hlen\u2026",
    "quotas.pickTeam": "Team ausw\xE4hlen\u2026",
    "quotas.amountHint": "Ganze Euro \u2014 keine Dezimalstellen",
    "quotas.periodStart": "Zeitraum-Beginn",
    "quotas.periodEnd": "Zeitraum-Ende",
    "quotas.amount": "Zielbetrag",
    "quotas.currency": "W\xE4hrung",
    "quotas.err.targetZero": "Diese Quota hat noch kein Ziel",
    "quotas.err.computeFailed": "Zielerreichung konnte nicht berechnet werden",
    "quotas.err.ownerXorTeam": "W\xE4hlen Sie genau eines: Inhaber oder Team.",
    "quotas.archive.title": "Quota archivieren",
    "quotas.archive.confirm": "Das Archivieren entfernt diese Quota aus der Liste und stoppt die Verfolgung der Zielerreichung. Archivierte Quotas k\xF6nnen nicht bearbeitet werden.",
    "settings.tab.installation": "Installation",
    "settings.tab.capture": "Erfassung",
    "installationSettings.orgTitle": "Organisation",
    "installationSettings.orgSub": "Wie diese Installation hei\xDFt und in welcher Zeitzone jede Auswertungsperiode berechnet wird.",
    "installationSettings.currencyTitle": "W\xE4hrung",
    "installationSettings.currencySub": "Die eine W\xE4hrung, in die jede Auswertung alle Betr\xE4ge umrechnet.",
    "installationSettings.name": "Name der Organisation",
    "installationSettings.nameHint": "Wird \xFCberall dort angezeigt, wo das Produkt Ihre Organisation benennt.",
    "installationSettings.timezone": "Zeitzone f\xFCr Auswertungen",
    "installationSettings.timezoneHint": "IANA-Zonenname (zum Beispiel Europe/Berlin). Periodengrenzen aller Auswertungen werden darin berechnet, unabh\xE4ngig von Ihrer eigenen Anzeigezeitzone.",
    "installationSettings.baseCurrency": "Basisw\xE4hrung",
    "installationSettings.baseCurrencyHint": "ISO-4217-Code, in den alle Betr\xE4ge f\xFCr Auswertungen umgerechnet werden. \xC4nderbar, bis der erste Deal dagegen umgerechnet wurde.",
    "installationSettings.baseCurrencyLocked": "Gesperrt: Es wurden bereits Deals gegen diese W\xE4hrung umgerechnet \u2014 eine \xC4nderung w\xFCrde jede darauf aufbauende Auswertung neu bedeuten.",
    "installationSettings.save": "Speichern",
    "captureSettings.title": "Erfassung",
    "captureSettings.sub": "Wie erfasste Unternehmen und Kontakte nach ihrer Erstellung angereichert werden.",
    "captureSettings.autoEnrich.label": "Erfasste Unternehmen automatisch anreichern",
    "captureSettings.autoEnrich.help": "Wenn aktiviert, erh\xE4lt jedes aus erfassten E-Mails erstellte Unternehmen automatisch ein Web-Dossier \u2014 seine Website wird gelesen und sein Profil ausgef\xFCllt. L\xE4uft unter einem Tageslimit.",
    "captureSettings.adminOnly": "Nur ein Administrator oder Ops kann dies \xE4ndern.",
    "ownDomains.companyTitle": "Unternehmens-Domains",
    "ownDomains.title": "Eigene E-Mail-Domains",
    "ownDomains.sub": "Die Domains, die zu diesem Unternehmen geh\xF6ren. Schreiben sich Kolleg:innen untereinander, wird diese Nachricht nicht gespeichert. Auch nicht f\xFCr Sie.",
    "ownDomains.irreversible": "Eine Domain hier einzutragen wirkt ab der n\xE4chsten Nachricht. Wird sie sp\xE4ter entfernt, wird ab diesem Zeitpunkt wieder erfasst. Was \xFCbersprungen wurde, solange sie eingetragen war, liefert kein Postfach ein zweites Mal. Bereits erfasste E-Mails bleiben.",
    "ownDomains.fromCompany": "Aus dem Unternehmensprofil. Dort zu \xE4ndern:",
    "ownDomains.empty": "Keine weiteren Domains eingetragen. Tragen Sie eine ein, wenn Ihr Unternehmen unter mehr als einer Domain schreibt.",
    "ownDomains.confirmed": "best\xE4tigt",
    "ownDomains.candidate": "aus einem verbundenen Postfach, noch nicht best\xE4tigt",
    "ownDomains.add": "Hinzuf\xFCgen",
    "ownDomains.addLabel": "Eigene Domain hinzuf\xFCgen",
    "ownDomains.placeholder": "beispiel.de",
    "ownDomains.remove": "{domain} entfernen",
    "webhooks.title": "Webhooks",
    "webhooks.sub": "Ausgehende Abonnements, die signierte HTTP-POSTs f\xFCr ausgew\xE4hlte Ereignisse empfangen.",
    "webhooks.new": "Neues Abonnement",
    "webhooks.notConfigured": "Ausgehende Webhooks sind auf dieser Installation nicht aktiviert \u2014 zuerst muss ein Signaturschl\xFCssel konfiguriert werden.",
    "webhooks.state.active": "Aktiv",
    "webhooks.state.paused": "Pausiert",
    "webhooks.updated": "Aktualisiert {date}",
    "webhooks.field.targetUrl": "Ziel-URL",
    "webhooks.field.eventTypes": "Ereignistypen",
    "webhooks.field.state": "Status",
    "webhooks.edit": "Bearbeiten",
    "webhooks.archive": "Archivieren",
    "webhooks.archiveConfirm": "Das Archivieren stoppt jede Zustellung f\xFCr dieses Abonnement. Dies kann nicht r\xFCckg\xE4ngig gemacht werden.",
    "webhooks.rotate": "Schl\xFCssel rotieren",
    "webhooks.rotateConfirm.title": "Signaturschl\xFCssel rotieren?",
    "webhooks.rotateConfirm.body": "Mit dem Best\xE4tigen wird der aktuelle Schl\xFCssel sofort ung\xFCltig und der neue Schl\xFCssel danach einmalig angezeigt. Kopieren Sie ihn und aktualisieren Sie Ihren Empf\xE4nger, sobald die Rotation abgeschlossen ist.",
    "webhooks.secret.title": "Signaturschl\xFCssel",
    "webhooks.secret.warning": "Dieser Schl\xFCssel wird nur einmal angezeigt und kann danach nicht erneut abgerufen werden. Speichern Sie ihn jetzt \u2014 Zustellungen werden damit signiert.",
    "webhooks.secret.copy": "Kopieren",
    "webhooks.secret.copied": "Kopiert",
    "webhooks.secret.copyFailed": "Automatisches Kopieren fehlgeschlagen \u2014 bitte den Schl\xFCssel manuell ausw\xE4hlen und kopieren.",
    "webhooks.secret.done": "Fertig",
    "webhooks.deliveries.show": "Zustellungen anzeigen",
    "webhooks.deliveries.hide": "Zustellungen ausblenden",
    "webhooks.deliveries.empty": "Noch keine Zustellversuche.",
    "webhooks.deliveries.deadLetterGroup": "Dead-Letter ({count})",
    "webhooks.deliveries.allGroup": "Weitere Versuche",
    "webhooks.deliveries.column.status": "Status",
    "webhooks.deliveries.column.event": "Ereignis",
    "webhooks.deliveries.column.attempts": "Versuche",
    "webhooks.deliveries.column.lastStatusCode": "Letzter Status",
    "webhooks.deliveries.column.lastError": "Letzter Fehler",
    "webhooks.deliveries.column.created": "Erstellt",
    "webhooks.deliveries.column.resolved": "Abgeschlossen / n\xE4chster Versuch",
    "webhooks.deliveries.status.pending": "Ausstehend",
    "webhooks.deliveries.status.delivered": "Zugestellt",
    "webhooks.deliveries.status.retrying": "Wird wiederholt",
    "webhooks.deliveries.status.dead_lettered": "Dead-Letter",
    "webhooks.deliveries.replay": "Erneut zustellen",
    "webhooks.deliveries.replayConfirm.title": "Diese Zustellung erneut versuchen?",
    "webhooks.deliveries.replayConfirm.body": "Versucht die Zustellung sofort erneut, signiert mit dem aktuellen Schl\xFCssel und einem neuen Zeitstempel. Es wird nicht auf den n\xE4chsten geplanten Versuch gewartet.",
    "reindexbanner.needed": "Neuindizierung erforderlich",
    "reindexbanner.link": "In den Einstellungen pr\xFCfen",
    "embedreindex.title": "Suchindex",
    "embedreindex.sub": "Der Neuindizierungsstatus des Embedding-Speichers \u2014 nur admin/ops, auch zum Ansehen.",
    "embedreindex.loading": "Indexstatus wird gepr\xFCft\u2026",
    "embedreindex.statusUnavailable": "Der Indexstatus ist gerade nicht verf\xFCgbar.",
    "embedreindex.statusIdle": "Aktuell",
    "embedreindex.statusNeeded": "Neuindizierung erforderlich",
    "embedreindex.statusReembedding": "Neuindizierung l\xE4uft\u2026",
    "embedreindex.lastProgress": "Letzter Fortschritt vor {duration}",
    "embedreindex.entitiesPending": "{count} Eintr\xE4ge ausstehend",
    "embedreindex.workspacePending": "{count} ausstehend",
    "embedreindex.reviewCta": "Pr\xFCfen & neu indizieren",
    "embedreindex.rebuildCta": "Index neu aufbauen",
    "embedreindex.confirmTitle": "Neuindizierung starten",
    "embedreindex.rebuildTitle": "Suchindex neu aufbauen",
    "embedreindex.confirmCta": "Neuindizierung starten",
    "embedreindex.rebuildConfirmCta": "Jetzt neu aufbauen",
    "embedreindex.starting": "Wird gestartet\u2026",
    "embedreindex.previewLoading": "Umfang wird gesch\xE4tzt\u2026",
    "embedreindex.estimateEntities": "Neu einzubettende Eintr\xE4ge:",
    "embedreindex.estimateTokens": "Gesch\xE4tzte KI-Tokens:",
    "embedreindex.estimateCost": "Gesch\xE4tzte Kosten:",
    "embedreindex.estimateQualityHeuristic": "Heuristische Sch\xE4tzung \u2014 eine kalte Arbeitsmengen-Untergrenze, kein beobachteter Verbrauch.",
    "embedreindex.utilizationTitle": "Budgetauswirkung",
    "embedreindex.impact.normal": "normal",
    "embedreindex.impact.degraded": "w\xFCrde in den Sparmodus wechseln",
    "embedreindex.impact.queued": "w\xFCrde in die Warteschlange gestellt",
    "consent.title": "Zugriff autorisieren",
    "consent.asks": "{client} m\xF6chte in Margince als du handeln.",
    "consent.redirectsTo": "Margince sendet die Autorisierung zur\xFCck an {host}.",
    "consent.redirectsToLoopback": "Das ist eine Adresse auf diesem Computer, und diese Verbindung kann nicht belegen, welches Programm dort lauscht.",
    "consent.lend": "Leih ihm einen deiner Agent-Passports",
    "consent.grantedNote": "Diese Verbindung erh\xE4lt genau die gezeigten Berechtigungen \u2014 die dieses Passports.",
    "consent.offline": "Sie bleibt verbunden, ohne erneut zu fragen, und erneuert den Zugriff, bis du ihn widerrufst.",
    "consent.approve": "Autorisieren",
    "consent.deny": "Zugriff verweigern",
    "consent.emptyTitle": "Du brauchst zuerst einen Agent-Passport",
    "consent.emptyBody": "Ein Passport ist die Vollmacht, die du einem Agenten leihst \u2014 er \xFCberschreitet nie deine eigenen Berechtigungen, und du kannst ihn jederzeit widerrufen. Stell einen aus, und wir bringen dich hierher zur\xFCck, um die Verbindung mit {client} abzuschlie\xDFen.",
    "consent.emptyCta": "Passport ausstellen",
    "consent.expires": "l\xE4uft ab am {date}",
    "consent.resumeTitle": "Verbindung mit {client} abschlie\xDFen",
    "consent.resumeBody": "Du bist hierher gekommen, um einen Passport f\xFCr {client} auszustellen. Sobald du einen hast, machst du dort weiter, wo du aufgeh\xF6rt hast.",
    "consent.resume": "Verbindung fortsetzen",
    "consent.resumeDismiss": "Diese Verbindung abbrechen",
    "consent.reentering": "Verbinde erneut\u2026",
    "consent.backToApp": "Zur\xFCck zu Margince",
    "consent.staleTitle": "Diese Anfrage ist abgelaufen",
    "consent.staleBody": "Die Verbindungsanfrage ist nicht mehr g\xFCltig. Geh zur\xFCck zur App, die du verbinden wolltest, und starte erneut \u2014 ein Neuladen dieser Seite hilft nicht.",
    "consent.unlendableTitle": "Dieser Passport kann nicht mehr verliehen werden",
    "consent.unlendableBody": "Der f\xFCr {client} gew\xE4hlte Passport wurde widerrufen, ist abgelaufen oder bereits an eine andere Verbindung gebunden. W\xE4hle unten einen anderen aus.",
    "consent.invalidTitle": "Diese Verbindungsanfrage konnte nicht abgeschlossen werden",
    "consent.invalidBody": "Diese Installation autorisiert die Anfrage in dieser Form nicht \u2014 die App ist hier m\xF6glicherweise nicht mehr registriert. Geh zur\xFCck zur App, die du verbinden wolltest, und starte erneut.",
    "consent.unnamedPassport": "Unbenannter Passport ({id})",
    "person.thin.title": "Was wir bisher wissen",
    "person.thin.known": "Wir haben {what} zu {name}, aber niemand hier hat bisher einen erfassten Austausch mit ihnen.",
    "person.thin.remediation.capture": "Verbinden Sie das Postfach, das mit ihnen schreibt - dann fuellt sich diese Seite von selbst, jedes Feld mit seiner Quelle.",
    "person.thin.remediation.employer": "Hinterlegen Sie den Arbeitgeber, dann liest Margince dessen Website nach ihrer Rolle.",
    "person.thin.logFirst": "Ersten Kontakt erfassen",
    "person.timeline.all": "Alle",
    "person.timeline.messages": "Nachrichten",
    "person.timeline.meetings": "Termine",
    "person.timeline.tasks": "Aufgaben",
    "person.enriched.title": "Was Margince gelesen hat",
    "person.enriched.sub": "Jeder Wert mit dem Text, aus dem er gelesen wurde. Eine Korrektur bleibt bestehen.",
    "person.enriched.field.title": "Position",
    "person.enriched.field.phone": "Telefon",
    "person.enriched.field.role": "Rolle",
    "person.enriched.field.linkedin": "LinkedIn",
    "person.enriched.field.org_name": "Unternehmen",
    "person.enriched.readFrom": "Gelesen aus {source} am {when}",
    "person.enriched.correctedByYou": "Von Ihnen korrigiert",
    "person.enriched.confirmed": "Best\xE4tigt",
    "person.enriched.correct": "Korrigieren",
    "person.enriched.confirm": "Das stimmt",
    "person.enriched.save": "Korrektur speichern",
    "person.enriched.cancel": "Abbrechen",
    "person.graph.loading": "Das Netzwerk um diesen Kontakt wird gelesen \u2026",
    "person.graph.routeTitle": "Der w\xE4rmste Weg hinein",
    "person.graph.routeDirect": "{name} steht bereits im Austausch mit ihnen.",
    "person.graph.routeVia": "{name} steht im Austausch mit {through} im selben Unternehmen.",
    "person.graph.noRoute": "Bisher steht hier niemand im Austausch mit ihnen oder mit jemandem in ihrem Unternehmen.",
    "person.graph.direct": "Wer sie kennt",
    "person.graph.directSub": "Kolleginnen und Kollegen, die selbst mit diesem Kontakt korrespondiert haben.",
    "person.graph.noDirect": "Hier hat niemand mit ihnen korrespondiert.",
    "person.graph.account": "Im selben Unternehmen",
    "person.graph.accountSub": "Ihre Kolleginnen und Kollegen \u2014 und wer hier zu jedem den w\xE4rmsten Draht hat.",
    "person.graph.noAccount": "Keine weiteren Kontakte in diesem Unternehmen erfasst.",
    "person.graph.omitted": "Ein Teil davon ist ausgeblendet, weil die Berechtigung daf\xFCr fehlt.",
    "person.graph.noEdge": "Keine erfasste Korrespondenz mit {name}.",
    "person.graph.withColleague": "mit {name}",
    "person.graph.withContact": "mit diesem Kontakt",
    "person.graph.counts": "{total} Interaktionen in 90 Tagen \xB7 {inbound} eingehend, {outbound} ausgehend",
    "person.graph.countsOnly": "Nur Z\xE4hlwerte \u2014 die Nachrichten selbst bleiben in der Chronik.",
    "person.graph.untitledMessage": "Nachricht ohne Betreff",
    "person.graph.dropped": "{count} weitere werden nicht angezeigt.",
    "person.moment.dismiss": "Nicht jetzt",
    "person.moment.recommended": "Als N\xE4chstes:",
    "person.moment.willConfirm": "wird zur Best\xE4tigung vorgelegt",
    "person.moment.blocked": "F\xFCr diesen Datensatz nicht verf\xFCgbar.",
    "person.moment.kind.replied_after_gap": "Sie haben sich gemeldet",
    "person.moment.kind.unanswered_inbound": "Antwort offen",
    "person.moment.kind.meeting_ahead": "Steht an",
    "person.moment.kind.task_overdue": "\xDCberf\xE4llig",
    "person.moment.kind.went_quiet": "Still geworden",
    "person.change.repliedAfterGap": "Antwort nach {days} stillen Tagen.",
    "person.change.wentQuiet": "Seit {days} Tagen ist nichts passiert.",
    "person.change.warmed": "Die Beziehung ist von {from} auf {to} gestiegen.",
    "person.change.cooled": "Die Beziehung ist von {from} auf {to} gefallen.",
    "person.band.none": "kein Kontakt",
    "person.band.weak": "schwach",
    "person.band.moderate": "mittel",
    "person.band.strong": "stark",
    "person.pulse.title": "Beziehung",
    "person.pulse.warmestIs": "{name} hat hier die engste Beziehung.",
    "person.pulse.nobodyYet": "Niemand hier hat bisher einen erfassten Austausch mit ihnen.",
    "person.pulse.lastInbound": "Letzte Nachricht von ihnen",
    "person.pulse.lastOutbound": "Letzte Nachricht von uns",
    "person.pulse.neverInbound": "nie",
    "person.pulse.neverOutbound": "nie",
    "person.pulse.why": "Wie das berechnet wird",
    "person.pulse.arithmetic": "Wert {score}/100 = 100 x Aktualitaet {recency} x Haeufigkeit {frequency} x Gegenseitigkeit {reciprocity}. Beim Lesen berechnet, nie gespeichert.",
    "person.identity.title": "Identitaet",
    "person.identity.email": "E-Mail",
    "person.identity.phone": "Telefon",
    "person.identity.currentRole": "Aktuelle Rolle",
    "person.identity.buyingRole": "Rolle im Kaufprozess",
    "person.career.title": "Fruehere Rollen",
    "person.consent.title": "Ausgehend-Schutz",
    "person.consent.allowed": "Erlaubt: {purposes}",
    "person.consent.noneGranted": "Kein Zweck ist eingewilligt, ausgehende Nachrichten bleiben blockiert.",
    "person.consent.blocked": "Blockiert: {purposes}",
    "person.network.title": "Wer kennt sie hier",
    "person.network.twoWay": "{count} beidseitige Kontakte in 90 Tagen",
    "person.network.oneSided": "{count} Kontakte in 90 Tagen, einseitig",
    "person.network.replied": "antwortete {when}",
    "person.page.loading": "Wird geladen\u2026",
    "person.page.notOpened": "Dieser Kontakt konnte nicht ge\xF6ffnet werden.",
    "person.page.asideLabel": "Beziehungskontext",
    "person.page.buyingRole": "Rolle im Kauf",
    "person.page.owner": "Zust\xE4ndig",
    "person.page.ownerAssigned": "Zugewiesen",
    "person.page.ownerUnassigned": "Nicht zugewiesen",
    "person.page.linkedin": "LinkedIn",
    "person.page.tabPlaceholder": "Dieser Reiter ist noch nicht gebaut. Die \xDCbersicht tr\xE4gt die Beziehung; hier kommt {topic} hin.",
    "person.tab.overview": "\xDCbersicht",
    "person.tab.activity": "Aktivit\xE4t",
    "person.tab.deals": "Deals",
    "person.tab.meetings": "Termine",
    "person.tab.research": "Recherche",
    "person.tab.files": "Dateien",
    "person.tab.history": "Verlauf",
    "person.topic.overview": "die \xDCbersicht",
    "person.topic.activity": "die Aktivit\xE4t",
    "person.topic.deals": "die Deals",
    "person.topic.meetings": "die Termine",
    "person.topic.research": "die Recherche",
    "person.topic.files": "die Dateien",
    "person.topic.history": "den Verlauf",
    "person.action.email": "E-Mail",
    "person.action.call": "Anrufen",
    "person.action.book": "Termin",
    "person.action.addTask": "Aufgabe",
    "person.action.research": "Recherche",
    "person.action.more": "Weitere Aktionen",
    "person.strip.lastInbound": "Zuletzt eingehend",
    "person.strip.lastOutbound": "Zuletzt ausgehend",
    "person.strip.reciprocity": "Gegenseitigkeit",
    "person.strip.openDeal": "Offener Deal",
    "person.strip.nextMeeting": "N\xE4chster Termin",
    "person.strip.consent": "Einwilligung",
    "person.strip.notShown": "Nicht sichtbar",
    "person.strip.never": "Nie",
    "person.strip.today": "Heute",
    "person.strip.yesterday": "Gestern",
    "person.strip.days": "vor {count} Tagen",
    "person.strip.inOut": "{inbound} ein \xB7 {outbound} aus",
    "person.strip.noOpenDeal": "Kein offener Deal",
    "person.strip.noMeeting": "Keiner",
    "person.consent.allowedWord": "Erlaubt",
    "person.consent.blockedWord": "Gesperrt",
    "person.consent.unknownWord": "Unbekannt",
    "person.today.heading": "Heute mit {name}",
    "person.today.source": "{count} Beleg",
    "person.today.sources": "{count} Belege",
    "person.today.updated": "Aktualisiert {when}",
    "person.today.freshToday": "heute",
    "person.today.freshYesterday": "gestern",
    "person.today.freshDaysAgo": "vor {count} Tagen",
    "person.brief.title": "Beziehungs-Briefing",
    "person.brief.reading": "Die Beziehung wird gelesen\u2026",
    "person.brief.empty": "Es wurde noch nichts erfasst, woraus dieses Briefing geschrieben werden k\xF6nnte.",
    "person.brief.sourceEmail": "E-Mail-Verlauf",
    "person.brief.sourceDeal": "Deal-Notizen",
    "person.matters.title": "Was {name} wichtig ist",
    "person.matters.priorities": "Priorit\xE4ten",
    "person.matters.objections": "Einw\xE4nde",
    "person.matters.successCriteria": "Erfolgskriterien",
    "person.matters.absent": "Noch nichts erfasst",
    "person.commercial.title": "Offener Deal & Rolle im Kauf",
    "person.commercial.withheld": "Sie haben keinen Zugriff auf die Deals dieser Person.",
    "person.commercial.noDeal": "Kein offener Deal.",
    "person.commercial.closes": "Abschluss {date}",
    "person.commercial.committee": "Entscheidergremium",
    "person.commercial.openDeal": "Deal \xF6ffnen",
    "person.loops.title": "Zusagen & offene Punkte",
    "person.loops.empty": "In den erfassten Gespr\xE4chen wurde nichts zugesagt und nichts gefragt.",
    "person.loops.ours": "Sie",
    "person.loops.question": "Offene Frage",
    "person.loops.overdue": "{count} Tage \xFCberf\xE4llig",
    "person.loops.due": "f\xE4llig {when}",
    "person.loops.dueToday": "heute",
    "person.loops.dueTomorrow": "morgen",
    "person.loops.dueInDays": "in {count} Tagen",
    "person.loops.waiting": "wartet",
    "person.loops.open": "offen",
    "person.memory.title": "Gespr\xE4chsged\xE4chtnis",
    "person.memory.empty": "Auf diesem Kanal wurde noch nichts erfasst.",
    "person.memory.all": "Alle",
    "person.memory.email": "E-Mail",
    "person.memory.meetings": "Termine",
    "person.memory.calls": "Anrufe",
    "person.memory.notes": "Notizen",
    "person.memory.channelEmail": "E-Mail",
    "person.memory.channelMeeting": "Termin",
    "person.memory.channelCall": "Anruf",
    "person.memory.channelNote": "Notiz",
    "person.memory.replied": "Beantwortet",
    "person.memory.unanswered": "Unbeantwortet",
    "person.rail.nextActions": "N\xE4chste sinnvolle Schritte",
    "person.rail.reviewFirst": "Erst pr\xFCfen",
    "person.rail.blocked": "Gesperrt",
    "person.rail.ready": "Bereit",
    "person.rail.pulseTitle": "Beziehungspuls",
    "person.rail.explain": "Erkl\xE4ren",
    "person.rail.direction": "Richtung",
    "person.rail.twoWay": "Beidseitig",
    "person.rail.oneSided": "Einseitig",
    "person.rail.lastReply": "Letzte Antwort",
    "person.rail.coverage": "Abdeckung",
    "person.rail.colleagueOne": "1 Kollege",
    "person.rail.colleagues": "{count} Kolleginnen und Kollegen",
    "person.rail.trend": "Tendenz",
    "person.rail.noInbound": "Nichts eingehend",
    "person.rail.cooling": "K\xFChlt ab",
    "person.rail.warming": "Wird w\xE4rmer",
    "person.rail.overall": "Gesamt",
    "person.rail.thin": "D\xFCnn",
    "person.rail.atRisk": "Gef\xE4hrdet",
    "person.rail.strong": "Stark",
    "person.rail.whoKnows": "Wer kennt {name}",
    "person.rail.nobodyYet": "Bisher hatte hier niemand Kontakt mit ihnen.",
    "person.rail.exchanges": "{count} Kontakte",
    "person.rail.signals": "Signale & Risiken",
    "person.rail.noSignals": "An dieser Beziehung f\xE4llt nichts auf.",
    "person.rail.noReplyDays": "Seit {count} Tagen keine Antwort",
    "person.rail.repliedDaysAgo": "Antwort vor {count} Tagen",
    "person.rail.singleThreaded": "Nur ein Kontakt in diesem Deal",
    "person.rail.noMeetingBooked": "Kein n\xE4chster Termin vereinbart",
    "person.rail.consentTitle": "Einwilligung & Kan\xE4le",
    "person.rail.email": "E-Mail",
    "person.rail.phone": "Telefon",
    "person.rail.recentActivity": "Letzte Aktivit\xE4t",
    "person.rail.nothingCaptured": "Noch nichts erfasst.",
    "person.rail.viewAllActivity": "Alle Aktivit\xE4ten ansehen",
    "person.drawer.close": "Schlie\xDFen",
    "person.composer.title": "Follow-up entwerfen \xB7 {name}",
    "person.composer.to": "An",
    "person.composer.subject": "Betreff",
    "person.composer.body": "Nachricht",
    "person.composer.drafting": "Entwurf wird geschrieben\u2026",
    "person.composer.why": "Warum dieser Entwurf",
    "person.composer.consentUnknown": "F\xFCr diesen Kanal ist keine Einwilligungsentscheidung erfasst.",
    "person.composer.confirmFirst": "Der Versand erfolgt erst nach Freigabe. Dieser Entwurf wird nicht ohne Ihre Zustimmung gesendet.",
    "person.composer.reviewSend": "Pr\xFCfen & senden",
    "person.composer.staged": "Zur Freigabe vorgemerkt",
    "person.composer.aiDisclosure": "KI-unterst\xFCtzter Entwurf \xB7 jedes Wort pr\xFCfen",
    "person.research.title": "Tiefenrecherche \xB7 {name}",
    "person.research.publicOnly": "Nur \xF6ffentliche Quellen",
    "person.research.running": "\xD6ffentliche Quellen werden gelesen\u2026",
    "person.research.notConnected": "Noch kein Datenanbieter verbunden. Margince recherchiert nie aus eigener Befugnis zu einer Person \u2014 daf\xFCr braucht es einen lizenzierten Anbieter mit eigener Rechtsgrundlage.",
    "person.research.staged": "Die Recherche ist vorgemerkt. Am Datensatz von {name} \xE4ndert sich nichts, bis Sie pr\xFCfen und speichern.",
    "person.research.stats": "{sources} Quellen gelesen \xB7 {claims} belegte Aussagen",
    "person.research.dismiss": "Verwerfen",
    "person.research.discard": "Verwerfen",
    "person.research.save": "{count} Aussagen pr\xFCfen & speichern",
    "person.research.evidenceOrOmit": "KI-unterst\xFCtzt \xB7 nur mit Beleg \xB7 ausschlie\xDFlich \xF6ffentliche Informationen",
    "person.meeting.title": "Meeting-Briefing",
    "person.meeting.loading": "Briefing wird zusammengestellt\u2026",
    "person.meeting.assembledNow": "Soeben aus den aktuellen Daten zusammengestellt",
    "person.meeting.header": "Auf einen Blick",
    "person.meeting.goal": "Ziel dieses Meetings",
    "person.meeting.attendees": "Teilnehmende",
    "person.meeting.commitments": "Offene Zusagen",
    "person.meeting.deal_state": "Stand des Deals",
    "person.meeting.risks": "Risiken und Warnsignale",
    "person.meeting.talking_points": "Vorgeschlagene Gespr\xE4chspunkte",
    "person.meeting.company_context": "Unternehmenskontext",
    "co.strip.healthSummary": "Zustand",
    "co.strip.healthSummary.failingOf": "{failing} von {rated} gef\xE4hrdet",
    "co.strip.healthSummary.of": "{rated} von 3 bewertet",
    "today.source.suggestions": "die Empfehlungen"
  };

  // frontend/src/i18n/en.ts
  init_define_import_meta_env();
  var en = {
    "app.title": "Margince design tokens",
    "app.subtitle": "Ledger Green (ADR-0040) \u2014 canonical values mirror the spec mockups; tests pin them.",
    "theme.toDark": "Dark theme",
    "theme.toLight": "Light theme",
    // The two themes as the options of a choice — Settings → Account offers both at
    // once, so each is named by what it IS rather than by what picking it does. The
    // two labels above stay the names of the ICON-ONLY control on sign-in and
    // onboarding, where one button stands for the theme it switches to.
    "theme.light": "Light",
    "theme.dark": "Dark",
    "section.surfaces": "Surfaces",
    "section.accentAi": "Accent & AI",
    "section.text": "Text",
    "section.status": "Status",
    "section.typeRamp": "Type ramp",
    "section.trust": "Trust primitives (B-EP09.3a)",
    "type.display": "Display \u2014 Outfit 600",
    "type.body": "Body \u2014 DM Sans 400, the default reading face.",
    "type.mono": "Mono \u2014 JetBrains Mono, evidence snippets and IDs.",
    "trust.accept": "Accept",
    "trust.edit": "Edit",
    "trust.dismiss": "Dismiss",
    "trust.save": "Save",
    "trust.typedByYou": "typed by you",
    "trust.typedByHuman": "typed by a person",
    "trust.typedByPrefix": "typed by",
    "trust.sourceUnknown": "source not recorded",
    "trust.agentTag": "agent: {agent}",
    "trust.connectorTag": "via {connector}",
    "trust.dismissed": "Suggestion dismissed.",
    "trust.stagedProposal": "staged proposal",
    "trust.resolvedValue": "resolved value",
    "trust.editValue": "Edit {description}",
    "trust.evidenceFrom": "Evidence from {source}",
    "history.created": "\u2014 created \u2014",
    "history.oldValue": "Previous value",
    "history.newValue": "New value",
    "history.cleared": "\u2014 cleared \u2014",
    "history.passport": "Agent passport",
    "history.empty": "No changes recorded",
    "history.onBehalfOf": "on behalf of {name}",
    "history.fieldEmpty": "Set on create and never changed \u2014 the audit log records no edits. An empty history is honest, not a gap.",
    "history.filterEmpty": "No changes match this filter.",
    "history.clearFilter": "Clear filters",
    "history.allFields": "All fields",
    "history.actorAll": "All",
    "history.actorHuman": "Human",
    "history.actorAgent": "Agent",
    "history.tabChanges": "Changes",
    "history.tabFields": "Field history",
    "confidence.high": "high",
    "confidence.med": "medium",
    "confidence.low": "low",
    "autonomy.auto": "auto-execute",
    "autonomy.confirm": "confirm-first",
    "nav.home": "Home",
    "nav.contacts": "Contacts",
    "nav.companies": "Companies",
    "nav.leads": "Leads",
    "nav.deals": "Pipeline",
    "nav.tasks": "Tasks",
    "nav.inbox": "Approvals",
    "nav.reports": "Reports",
    "nav.ai": "Ask Margince",
    "nav.settings": "Settings",
    "nav.design": "Design system",
    "nav.automations": "Automations",
    "nav.group.records": "Records",
    "nav.group.work": "Work",
    "nav.group.intelligence": "Intelligence",
    "nav.dedupe": "Duplicates",
    "nav.products": "Products",
    "nav.offerTemplates": "Offer templates",
    "nav.offers": "Offer",
    "nav.share": "Sharing",
    "nav.search": "Search results",
    "shell.railAria": "Primary navigation",
    "shell.logoAria": "Margince",
    "shell.search": "Search",
    "shell.signOutAria": "Sign out",
    "shell.collapse": "Collapse sidebar",
    "shell.expand": "Expand sidebar",
    "shell.accountAria": "Account",
    "shell.account": "Account",
    "shell.theme": "Theme",
    "shell.views": "Views",
    "shell.more": "More",
    "shell.unknownPage": "Not found",
    "shell.closeMenu": "Close",
    // The sidebar's second level. The control READS one word at every depth; its
    // accessible name says where it leads, and the level of destinations needs a
    // name of its own to be led back to.
    "shell.navBack": "Back",
    "shell.navBackTo": "Back to {name}",
    "shell.navTop": "Destinations",
    // At phone width a section's entries are reached from the page head. The
    // control READS the entry it is on; the name says what pressing it does and
    // keeps that word inside itself (WCAG 2.5.3).
    "shell.sectionSwitch": "{name} \u2014 change section",
    "agent.title": "Margince AI",
    "agent.regionAria": "Margince AI status",
    "agent.configured": "Configured",
    "agent.exampleActivity": "Enriching 4 new contacts",
    "agent.exampleRouting": "Local + cloud",
    "agent.exampleCost": "\u20AC2.41",
    "agent.fixture": "Example data",
    "agent.approvals": "Approvals waiting",
    "agent.toolsTitle": "Agent tools",
    "agent.toolsSummary": "{auto} auto \xB7 {confirm} confirm",
    "agent.activityLabel": "Activity",
    "agent.routingLabel": "Routing",
    "agent.spendLabel": "Spend today",
    "locale.name.en": "English",
    "locale.name.de": "Deutsch",
    "locale.name.vi": "Ti\u1EBFng Vi\u1EC7t",
    "locale.switchLabel": "Language",
    "screen.pending": "Not built yet \u2014 this surface arrives with its build ticket.",
    // The composed extension tier (ADR-0069): #/ext/<unit>. The registry is
    // generated per installation, so these two strings are the only part of a
    // unit surface the core catalogs own.
    "ext.notFound": "No extension named \u201C{name}\u201D is enabled on this installation.",
    "ext.operations": "Published operations",
    // The reference extension's own screen (#/ext/notes) carries no keys here:
    // a unit that ships a screen ships its copy with it, under
    // extensions/<unit>/frontend/i18n/, namespaced `ext<Unit>.` and merged into
    // the catalogue by gen-composition (see i18n/index.tsx).
    "search.title": "Search",
    "search.placeholder": "Search people, companies, deals, activities, leads\u2026",
    "search.empty": "No matches for \u201C{q}\u201D.",
    "search.group.person": "People",
    "search.group.organization": "Organizations",
    "search.group.deal": "Deals",
    "search.group.activity": "Activities",
    "search.group.lead": "Leads",
    "search.why": "Why this result",
    "search.relevance": "relevance {pct}%",
    "search.tier.authoritative": "verified",
    "search.tier.mirrored": "from HubSpot",
    "context.title": "Related evidence",
    "context.empty": "Nothing related yet.",
    "palette.aria": "Command palette",
    "palette.placeholder": "Jump to, or ask anything\u2026",
    "palette.empty": "No matches.",
    "palette.askAi": "Ask AI: \u201C{query}\u201D",
    "palette.typeScreen": "Screen",
    "palette.typeAction": "Action",
    "palette.typeRecord": "Record",
    "palette.seeAll": "See all results for \u201C{query}\u201D",
    "action.newDeal": "New deal",
    "action.readCompany": "Read a company",
    "action.booking": "Booking page",
    "fab.open": "Ask about this",
    "fab.close": "Close",
    "fab.panelAria": "Ask about this record",
    "fab.context": "Ask about {context}",
    "fab.scope": "Your agent reads only what you can see.",
    "fab.inputAria": "Your question",
    "fab.placeholder": "Ask about what you're looking at\u2026",
    "fab.send": "Ask",
    "explain.open": "Explain this number",
    "explain.title": "How this number is built",
    "explain.rate": "rate {rate} on {date}",
    "brief.nothingSent": "Nothing sent yet",
    "board.count": "{count} deals",
    "board.weighted": "weighted {value}",
    "deal.stalled": "stalled",
    "deal.singleThreaded": "single-threaded",
    "deal.staged": "staged",
    "deal.archived": "archived",
    "record.timeline": "Timeline",
    "record.edit": "Edit",
    "record.save": "Save",
    "record.archive": "Archive",
    "record.disqualify": "Disqualify",
    "record.archiveConfirm": "Are you sure? This archives the record \u2014 there is no undo control.",
    "record.disqualifyConfirm": "Are you sure? This disqualifies and archives the lead \u2014 there is no undo control.",
    "record.archived": "Archived",
    "record.archivedReadOnly": "This company is archived. Restore it to change anything on it.",
    "record.share": "Share",
    "record.moreActions": "More actions",
    "record.fullHistory": "Full history",
    "share.title": "Share this record",
    "share.ceiling.pre": "A grant changes who can see ",
    "share.ceiling.recordEmphasis": "exactly this one record",
    "share.ceiling.mid": " \u2014 nothing else about a person's scope moves. A share is capped at your own access, ",
    "share.ceiling.noWider": "no wider",
    "share.ceiling.post": ".",
    "share.unknownRecord": "This isn't a record that can be shared.",
    "share.grantAccess": "Grant access",
    "share.subject": "Person or team",
    "share.alreadyGranted": "already has a grant",
    "share.kindPerson": "Person",
    "share.kindTeam": "Team",
    "share.access": "Access level",
    "share.access.read": "Read",
    "share.access.write": "Write",
    "share.access.readNote": "Can open and read this record \u2014 cannot edit or send.",
    "share.access.writeNote": "Can open, edit, and add to this record \u2014 not change ownership or sharing.",
    "share.expiry": "Expiry",
    "share.expiry.none": "No expiry (until revoked)",
    "share.expiry.day": "Expires in 24 hours",
    "share.expiry.week": "Expires in 7 days",
    "share.expiry.month": "Expires in 30 days",
    "share.reason": "Reason",
    "share.grant": "Grant access",
    "share.whoHasAccess": "Who has access",
    "share.grantedBy": "granted by",
    "share.revoke": "Revoke",
    "share.revokeConfirm": "Revoke this grant? The subject loses this record's access at the next request \u2014 there is no undo control.",
    "share.approvalRequired": "This share needs approval before it takes effect \u2014 it's been queued to the approval inbox, not applied yet.",
    "share.empty": "No manual grants on this record yet.",
    "share.teamMembers.one": "Team \xB7 {count} member",
    "share.teamMembers.other": "Team \xB7 {count} members",
    "share.rosterLoading": "Loading people and teams\u2026",
    "share.rosterErrorUsers": "Couldn't load the people list \u2014 teams are shown below.",
    "share.rosterErrorTeams": "Couldn't load the teams list \u2014 people are shown below.",
    "share.rosterErrorBoth": "Couldn't load people or teams.",
    "share.rosterEmpty": "No shareable people or teams found.",
    "edit.versionSkew": "This record changed since you opened it \u2014 reload and try again.",
    "merge.person": "Merge contact",
    "merge.org": "Merge company",
    "merge.searchPlaceholder": "Search\u2026",
    "merge.pickTarget": "Select the surviving record",
    "merge.confirm": "Merge {source} into {target}? {source} will be archived.",
    "merge.submit": "Merge",
    "tab.overview": "Overview",
    "tab.relationships": "People & companies",
    "tab.partner": "Partner",
    "tab.rollup": "Roll-up",
    "tab.history": "History",
    "rollup.weightedPipeline": "Weighted pipeline",
    "rollup.closedWon": "Closed-won (current quarter)",
    "rollup.activity30d": "Activity (30d)",
    "rollup.accounts": "Aggregated accounts",
    "rollup.excluded": "{count} account(s) not visible to you were excluded",
    "rollup.fxUnavailable": "A currency conversion rate is missing \u2014 the roll-up cannot be computed.",
    "rollup.computedAt": "Computed at {when}",
    "nav.partners": "Partners",
    "partner.setup": "Make this a partner",
    "partner.edit": "Edit partner",
    "partner.none": "Not a partner yet",
    "partner.organization": "Organization",
    "partner.role": "Partner role",
    "partner.roleAll": "All roles",
    "partner.certStatus": "Certification status",
    "partner.certStatusAll": "All statuses",
    "partner.marginTier": "Margin tier",
    "partner.stage": "Relationship stage",
    "partner.nextStep": "Next step",
    "partner.nextStepDue": "Next step due",
    "partner.servedSegments": "Served segments",
    "partner.servedSegmentsHint": "comma-separated",
    "partner.role.hosting": "Hosting",
    "partner.role.consulting": "Consulting",
    "partner.role.strategic": "Strategic",
    "partner.cert.applied": "Applied",
    "partner.cert.certified": "Certified",
    "partner.cert.suspended": "Suspended",
    "partner.marginTier.tier1": "Tier 1 (15%)",
    "partner.marginTier.tier2": "Tier 2 (20%)",
    "partner.marginTier.tier3": "Tier 3 (25%)",
    "partner.stage.research": "Research",
    "partner.stage.identified": "Identified",
    "partner.stage.contacted": "Contacted",
    "partner.stage.inConversation": "In conversation",
    "partner.stage.fitConfirmed": "Fit confirmed",
    "partner.stage.agreementPending": "Agreement pending",
    "partner.stage.active": "Active",
    "partner.stage.activeReferring": "Active \u2014 referring",
    "partner.stage.dormant": "Dormant",
    "partner.stage.noFit": "No fit",
    "rel.add": "Add relationship",
    "rel.kind": "Kind",
    "rel.role": "Role",
    "rel.startedAt": "Started",
    "rel.endedAt": "Ended",
    "rel.current": "current",
    "rel.remove": "Remove",
    "rel.removeConfirm": "Are you sure? This removes the relationship \u2014 there is no undo control.",
    "rel.empty": "No relationships yet",
    "rel.counterparty": "Linked to",
    "rel.dates": "Dates",
    "rel.pickCounterparty": "Select the other side",
    "rel.addConfirm": "Add a {kind} link to {target}.",
    "rel.kind.employment": "Employment",
    "rel.kind.dealStakeholder": "Deal stakeholder",
    "rel.kind.projectStakeholder": "Project stakeholder",
    "rel.kind.partnerOf": "Partner of",
    "rel.kind.referredBy": "Referred by",
    "rel.kind.coSellWith": "Co-sell with",
    "common.error": "Couldn't load this view.",
    // What a failure that carries no server problem is allowed to say. A rejected
    // fetch and a bug in our own code both report in wording nobody authored for
    // a reader, so the screen states the fact it can stand behind and stops.
    "common.errorNoCause": "The request failed. No cause reported.",
    "common.retry": "Retry",
    "common.empty": "Nothing here yet.",
    "common.saving": "Saving\u2026",
    // The app-level boundary's fallback. It says what happened and what to do
    // next, and nothing about the error itself: a render throw carries our own
    // internals, which the reader can neither read nor act on. Two sentences,
    // no dash (VOICE-RULE-5).
    "app.errorTitle": "This view stopped working.",
    "app.errorBody": "Try it again. If it keeps failing, reload the page.",
    "app.errorRetry": "Try again",
    "list.search": "Search",
    "list.sort": "Sort",
    "list.showArchived": "Show archived",
    "list.loadMore": "Load more",
    "list.sortNewest": "Newest",
    "list.sortScore": "Score",
    "list.viewAll": "All",
    "list.viewAZ": "A\u2013Z",
    "list.viewHighestScore": "Highest score",
    "list.viewHot": "Hot",
    "list.overlayReadOnly": "Sorting and filters read through HubSpot \u2014 open it there",
    // The list surface (design-system/listtable.tsx). The count says "loaded"
    // rather than a total on purpose: paging is a keyset cursor, so the number
    // of rows in hand is the only figure the client can state honestly.
    "table.range": "{first}\u2013{last} of {count} {unit}",
    "table.prev": "\u2039 Prev",
    "table.next": "Next \u203A",
    "table.rowsPerPage": "Rows per page",
    "table.perPage": "{count} per page",
    "table.sortedBy": "sorted by {column}",
    "table.columns": "Columns",
    "table.shownColumns": "Shown columns",
    "table.compact": "Compact",
    "table.sortBy": "Sort by {column}",
    "table.clearFilter": "Clear the {filter} filter",
    "table.noMatches": "No {unit} match these filters.",
    "table.clearFilters": "Clear filters",
    "table.none": "No {unit} yet.",
    "table.actions": "Actions",
    "table.rangeLoaded": "{first}\u2013{last} of {count} {unit} loaded so far",
    "unit.contacts": "contacts",
    "unit.companies": "companies",
    "unit.leads": "leads",
    "unit.partners": "partners",
    "unit.products": "products",
    "unit.offerTemplates": "offer templates",
    "table.filter": "Filter",
    "table.filterSearch": "Search attributes",
    "table.addFilter": "Add a filter",
    "table.filterIs": "is",
    "table.filterCondition": "Condition",
    "table.filterMore": "More actions for the {filter} filter",
    "table.deleteFilter": "Delete filter",
    "table.filterValueSearch": "Search {filter} values",
    "table.filterTypeToSearch": "Type to search",
    "table.filterSearching": "Searching\u2026",
    "table.filterSearchFailed": "The search failed. Try again.",
    "table.filterNoMatches": "No matches.",
    "overlay.unavailable": "Not available while reading from HubSpot \u2014 open it in HubSpot",
    "overlay.chipLabel": "Reading from HubSpot",
    "overlay.chipAria": "This installation reads records from a HubSpot mirror instead of native tables. Open Settings \u2192 Overlay to manage the connection.",
    "overlay.refused": "Not available while reading from HubSpot \u2014 the mirror can't serve this write.",
    "overlay.filterUnsupported": "This filter or sort isn't available while reading from HubSpot \u2014 remove it and try again.",
    "overlay.emptyOwnerHint": "An empty list here usually means the owner's HubSpot email doesn't match a workspace user, not an empty HubSpot portal.",
    "overlay.partialWriteBack": "Only the fields HubSpot accepts are written back \u2014 anything else here, including custom fields and owner, is not applied at all; HubSpot's current value is kept.",
    "overlay.title": "HubSpot mirror",
    "overlay.sub": "Connect the workspace's incumbent CRM so records read from its mirror instead of native tables.",
    "overlay.loading": "Loading the incumbent connection\u2026",
    "overlay.notConfigured": "Overlay mode isn't configured in this deployment.",
    "overlay.loadFailed": "Couldn't load the incumbent connection.",
    "overlay.empty": "No incumbent is connected. Connect HubSpot to read records from its mirror.",
    "overlay.adminOnly": "You do not have permission to connect HubSpot.",
    "overlay.region": "Region",
    "overlay.regionEu1": "EU",
    "overlay.regionUs": "United States",
    "overlay.token": "Private-app token",
    "overlay.tokenHint": "Sealed into the vault; never shown again.",
    "overlay.connect": "Connect HubSpot",
    "overlay.reconnect": "Reconnect",
    "overlay.connectConfirmTitle": "Connect HubSpot for the whole workspace?",
    "overlay.reconnectConfirmTitle": "Reconnect HubSpot for the whole workspace?",
    "overlay.connectConfirmBody": "This switches every seat's reads to HubSpot's mirror immediately, and records become read-only wherever the mirror can't serve a write. This affects the whole installation, not just your own session.",
    "overlay.statusActive": "Connected",
    "overlay.statusRevoked": "Revoked",
    "overlay.statusError": "Sync error",
    "overlay.connectedAt": "Connected {at}",
    "overlay.syncTitle": "Mirror sync",
    "overlay.syncLoading": "Loading sync status\u2026",
    "overlay.syncLoadFailed": "Couldn't load sync status.",
    "overlay.syncEmpty": "Nothing has synced yet.",
    "overlay.syncStateFresh": "Fresh",
    "overlay.syncStatePending": "Pending sync",
    "overlay.syncStateStale": "Stale",
    "overlay.backfillDone": "Backfill complete",
    "overlay.backfillPending": "Backfill in progress",
    "overlay.lastSynced": "Last synced {at}",
    "overlay.neverSynced": "Never synced",
    "overlay.budgetTitle": "API budget",
    "overlay.budgetLoading": "Loading the budget window\u2026",
    "overlay.budgetLoadFailed": "Couldn't load the budget window.",
    "overlay.budgetHeadroom": "Headroom: {headroom}",
    "overlay.budgetSources": "Force-fresh {forceFresh} \xB7 Poller {poller} \xB7 Capture {capture}",
    "overlay.budgetSearch": "Search API: {consumed} / {limit} per second",
    "overlay.bandOk": "Healthy",
    "overlay.bandWarn": "Approaching limit",
    "overlay.bandShed": "Shedding load",
    "overlay.reconcile": "Sync now",
    "overlay.reconcileQueued": "Sweep queued \u2014 the worker picks it up on its next poll (about every 2 minutes).",
    "overlay.disconnect": "Disconnect",
    "overlay.disconnectTitle": "Disconnect HubSpot?",
    "overlay.disconnectBody": "This purges the mirrored data and switches the workspace back to native records. The audit trail is kept.",
    "overlay.userMap.title": "Mirror user mapping",
    "overlay.userMap.sub": "Who each workspace user is as a {principal} user. This mapping is the whole of their mirror visibility.",
    "overlay.userMap.cost": "A user with no mapping sees no mirrored records at all \u2014 their lists come back empty.",
    "overlay.userMap.loading": "Loading the user mapping\u2026",
    "overlay.userMap.loadFailed": "Couldn't load the user mapping.",
    "overlay.userMap.adminOnly": "You do not have permission to review who is mapped.",
    "overlay.userMap.notOverlay": "This workspace reads from native tables, so there is nothing to map.",
    "overlay.userMap.notConfigured": "Overlay mode isn't configured in this deployment.",
    "overlay.userMap.empty": "This workspace has no users to map.",
    "overlay.userMap.view": "Grouping",
    "overlay.userMap.viewByUser": "By user",
    "overlay.userMap.viewByOwner": "By {principal} user",
    "overlay.userMap.principal.hubspot": "HubSpot",
    "overlay.userMap.principal.generic": "connected CRM",
    "overlay.userMap.you": "You",
    "overlay.userMap.matchEmail": "Matched by email",
    "overlay.userMap.matchManual": "Manual override",
    "overlay.userMap.map": "Map\u2026",
    "overlay.userMap.change": "Change\u2026",
    "overlay.userMap.unmap": "Unmap",
    "overlay.userMap.cancel": "Cancel",
    "overlay.userMap.pickerLabel": "Search {principal} users",
    "overlay.userMap.truncated": "The {principal} directory is longer than this list \u2014 someone you can't find here may be past the cut-off.",
    "overlay.userMap.directoryFailed": "Couldn't read the {principal} directory, so nobody can be picked right now.",
    "overlay.userMap.notMapped": "Not mapped",
    "overlay.userMap.chip.noEmailMatch": "No email match",
    "overlay.userMap.chip.ambiguousEmail": "Ambiguous email",
    "overlay.userMap.chip.blockedByAdmin": "Unmapped by an admin",
    "overlay.userMap.chip.notYetSynced": "Not synced yet",
    "overlay.userMap.chip.directoryUnavailable": "Reason unknown",
    "overlay.userMap.reason.noEmailMatch": "No {principal} user has this email address.",
    "overlay.userMap.reason.ambiguousEmail": "Two or more {principal} users share this email address, so no automatic match is safe.",
    "overlay.userMap.reason.blockedByAdmin": "An admin unmapped this user, and automatic matching will not map them again.",
    "overlay.userMap.reason.notYetSynced": "The {principal} directory hasn't listed this user yet.",
    "overlay.userMap.reason.directoryUnavailable": "Couldn't read the whole {principal} directory, so no reason can be derived.",
    "overlay.userMap.staleChip": "No longer in the {principal} directory",
    "overlay.userMap.staleNote": "This manual mapping grants no visibility. It is reported, never withdrawn automatically \u2014 the decision stays yours.",
    "overlay.userMap.unmapTitle": "Unmap this user?",
    "overlay.userMap.unmapSelfTitle": "Unmap yourself?",
    "overlay.userMap.unmapBody": "{user} will stop seeing every mirrored record until they are mapped again.",
    "overlay.userMap.unmapSelfBody": "You will stop seeing every mirrored record until you are mapped again. This tab stays reachable, so you can undo it here.",
    "overlay.userMap.sharedSeat": "Shared seat \u2014 {count} users",
    "overlay.userMap.ownerEmpty": "Nobody is mapped to a {principal} user yet.",
    "overlay.userMap.unmappedCountOne": "1 user is not mapped and isn't shown here \u2014 switch to By user to fix that.",
    "overlay.userMap.unmappedCount": "{count} users are not mapped and aren't shown here \u2014 switch to By user to fix that.",
    "overlay.userMap.partialView": "This grouping and count cover the users loaded so far. Load more to see the rest.",
    "people.name": "Name",
    "people.email": "Email",
    "people.capturedBy": "Captured by",
    "person.consent": "Consent",
    "consent.grant": "Grant",
    "consent.withdraw": "Withdraw",
    "consent.doubleOptIn": "Issue double opt-in",
    "consent.doiIssued": "One-time token (shown once):",
    "consent.doiExpires": "Expires",
    "consent.noRecord": "no record",
    "consent.noPurposes": "This workspace tracks no consent purposes yet.",
    "consent.defaultDeny": "Outbound is default-deny per purpose: a send is blocked unless an active, proven grant exists for that purpose. A grant for one purpose never authorizes another.",
    "consent.proofLog": "Proof log",
    "consent.proofEmpty": "No consent decision recorded for this purpose. An empty log is honest, not a gap.",
    "consent.sourceUnknown": "source not recorded",
    "consent.tokenLabel": "Confirmation token",
    "consent.tokenHint": "This purpose needs a double opt-in: paste the one-time token to make the grant effective.",
    "consent.actorHuman": "Human",
    "consent.actorAgent": "Agent",
    "consent.actorSystem": "System",
    "consent.actorConnector": "Connector",
    "consent.actorUnknown": "actor not recorded",
    "consent.purposesUnavailable": "Couldn't load the consent purpose catalogue, so which purposes need a double opt-in can't be shown right now.",
    "org.name": "Company",
    "org.industry": "Industry",
    "org.size": "Size",
    "org.classification": "Type",
    // Offered only where there is no partner programme yet: the tab that holds
    // the form appears once one exists, so this is how the first one is made.
    // Where the account stands with us, and what it is to us — the two
    // questions the retired classification answered with one value.
    "org.lifecycle": "Account lifecycle",
    "org.relationshipTypes": "Relationship to us",
    "org.lifecycle.unknown": "Not assessed",
    "org.lifecycle.target": "Target",
    "org.lifecycle.prospect": "Prospect",
    "org.lifecycle.opportunity": "Opportunity",
    "org.lifecycle.customer": "Customer",
    "org.lifecycle.former_customer": "Former customer",
    "org.lifecycle.disqualified": "Disqualified",
    "org.relType.customer": "Customer",
    "org.relType.partner": "Partner",
    "org.relType.supplier": "Supplier",
    "org.relType.investor": "Investor",
    "org.relType.portfolio_company": "Portfolio company",
    "org.relType.competitor": "Competitor",
    "org.relType.other": "Other",
    // Why a stored fact contradicts its own field. The fact is still shown
    // with its evidence — a reader can tell, and hiding it would be worse.
    "co.factSuspect.phoneShapedLocation": "Looks like a phone number",
    "co.factSuspect.notAPhone": "Does not look like a phone number",
    "co.factSuspect.notAYear": "Does not look like a year",
    "co.factSuspect.notAnEmail": "Does not look like an email address",
    "co.factSuspect.notASize": "Does not look like a headcount",
    // The three readings the overview leads with, and what performing a
    // suggestion means. "Whose move" is the question the 0-100 score was
    // mistaken for.
    "co.strip.title": "Where this account stands",
    "co.strip.convertedAsOf": "{count} converted, rates from {date}",
    "co.strip.noOpenDeals": "No open deals",
    "co.strip.pipeline": "Open pipeline",
    "co.description.label": "Description",
    "co.description.placeholder": "Add what this company does",
    "co.chip.linkedin": "LinkedIn",
    "co.strip.netInvoicedLifetime": "Net invoiced \xB7 lifetime",
    "co.strip.netInvoiced": "Net invoiced \xB7 12 months",
    "co.strip.overdue": "Overdue",
    // The collapsed slot's label, shown once in place of the strip's money
    // readings when the connection cannot answer any of them. Generic on
    // purpose: it stands for all of them at once.
    "co.strip.finance": "Finance",
    "co.strip.financeUnknown": "\u2014",
    "co.strip.fin.noConnection": "Connect your accounting",
    "co.strip.fin.unmapped": "Not matched to a customer yet",
    "co.strip.fin.syncing": "Syncing\u2026",
    "co.strip.fin.withheld": "You may not see this account's finance",
    "co.strip.fin.staleFigure": "Last synced a while ago \u2014 check the date",
    "co.strip.fin.errorFigure": "Last sync failed \u2014 this may not be current",
    "co.strip.fin.nothingBilled": "Nothing invoiced yet",
    "co.strip.fin.error": "Could not be read",
    "co.strip.fin.loading": "Loading\u2026",
    "co.strip.unpriced": "No convertible amount on these deals",
    "co.strip.pricedPartly": "{priced} of {total} deals priced",
    "co.strip.expectedClose": "Expected close",
    "co.strip.health": "Relationship",
    "co.strip.healthOneSided": "One-sided",
    "co.strip.healthBalanced": "Balanced exchange",
    "co.strip.replyShare": "{percent}% of the exchange is theirs",
    "co.strip.healthActive": "In conversation",
    "co.strip.healthQuiet": "Gone quiet",
    "co.strip.noInboundEver": "They have never written",
    "co.strip.account": "Stage",
    "co.strip.engagement": "Whose move",
    "co.strip.commercial": "Open work",
    "co.strip.engagement.never_contacted": "Never contacted",
    "co.strip.engagement.active": "In conversation",
    "co.strip.engagement.waiting_on_them": "Waiting on them",
    "co.strip.engagement.waiting_on_us": "Waiting on us",
    "co.strip.engagement.dormant": "Gone quiet",
    "co.strip.lastBoth": "They wrote {inbound} \xB7 we wrote {outbound}",
    "co.strip.never": "never",
    "co.strip.openDeals": "{count} open",
    "co.strip.stalled": "{count} stalled",
    "co.suggest.act.draftReply": "Draft a reply",
    "co.suggest.act.openDeal": "Open the deal",
    "co.suggest.act.addTask": "Add the next step",
    // A conversation shown as one event says what it IS before what it
    // says: the reader is scanning for an event, not a sentence.
    "timeline.group.thread": "{count} messages",
    "timeline.group.threadOne": "1 message",
    "timeline.group.bulk": "sent to {count} people",
    "timeline.group.bulkOne": "sent to 1 person",
    "timeline.group.expand": "Open",
    "timeline.group.collapse": "Close",
    "timeline.group.openThread": "View the whole thread",
    "timeline.group.mayContinue": "may continue earlier",
    "tab.people": "People",
    "tab.deals": "Deals",
    "tab.tasks": "Tasks",
    "tab.timeline": "History",
    "tab.documents": "Documents",
    "tab.profile": "Profile",
    // The brief under the questions it answers, and what kind of claim each
    // sentence makes — a judgment must not read as a stored fact.
    "co.brief.section.snapshot": "What they are",
    "co.brief.section.fit": "Why it matters to us",
    "co.brief.section.health": "How it stands",
    "co.brief.section.activity": "What happened",
    "co.brief.section.next_step": "What to do",
    "co.brief.nature.fact": "Fact",
    "co.brief.nature.assessment": "Our read",
    "co.brief.nature.recommendation": "Suggested",
    // The rail's own details grid: the account's own fields, at a glance above
    // the collapsible sections.
    "co.details.title": "Details",
    "co.details.address": "Address",
    "co.health.title": "How it stands",
    "co.health.empty": "No health reading on this account yet.",
    "co.health.dim.relationship": "Relationship",
    "co.health.dim.commercial": "Commercial",
    "co.health.dim.payment": "Payment",
    "co.health.overall": "Overall",
    "co.health.ratedOf": "from {rated} of 3",
    "co.health.rating.atRisk": "At risk",
    "co.health.rating.good": "Good",
    "co.health.rating.strong": "Strong",
    "co.health.payment.overdue": "Money is overdue right now.",
    "co.health.payment.late": "Typically pays {days} days after due.",
    "co.health.payment.onTime": "Pays on time.",
    "co.health.sinceInbound": "They last wrote {days} days ago",
    "co.health.replyBalance": "{percent}% of the exchange came from them",
    "co.health.activeContacts": "{count} people here have ever interacted",
    "co.health.openCommitments": "{count} open commitment(s)",
    "co.health.singleThreaded": "One contact carries this account",
    "org.partnerSetUp": "Set up partner programme",
    // The classification values a reader sees. The column stores the enum;
    // rendering the enum itself ("prospect") told a German reader nothing and
    // an English one only slightly more.
    "org.class.prospect": "Prospect",
    "org.class.customer": "Customer",
    "org.class.agency": "Agency",
    "org.class.reseller": "Reseller",
    "org.class.tech_vendor": "Tech vendor",
    "org.class.platform": "Platform",
    "org.class.partner": "Partner",
    "org.class.competitor": "Competitor",
    "org.class.other": "Other",
    "org.class.explain": "How this company relates to you \u2014 not a stage in a deal.",
    "signal.kind.stalled_deal": "Deal stalled",
    "signal.kind.champion_left": "Champion left",
    "signal.kind.reengagement": "Worth re-engaging",
    "signal.kind.buying_intent": "Buying intent",
    "signal.kind.risk": "Risk",
    "signal.kind.other": "Other",
    "signal.kind.contract_ended": "Contract ending",
    "signal.kind.new_opportunity": "New opportunity",
    "signal.kind.commitment_made": "Something was promised",
    "signal.kind.ghosted_thread": "No answer",
    "co.strip.signal": "Worth knowing",
    "co.routeIn.open": "Route in",
    "co.routeIn.title": "Who here talks to {name}",
    "co.routeIn.none": "Nobody here has written to them yet.",
    "co.routeIn.partial": "No way in among the connections this page could read \u2014 some were withheld or left out.",
    "co.routeIn.mayBeMore": "Some connections were withheld or left out, so there may be more.",
    "co.routeIn.band.strong": "in regular contact",
    "co.routeIn.band.some": "some contact",
    "co.routeIn.band.faint": "barely in contact",
    "co.routeIn.band.unknown": "contact on file, no pattern yet",
    "record.profile": "Profile",
    "record.context": "Context",
    "record.accountContext": "Account context",
    "co.pulse.created": "Created {when}",
    // The later of the two directions \u2014 which side wrote last moved to the
    // daily brief's own detail line, so the header states only that the
    // relationship is or is not live.
    "co.pulse.lastExchange": "Last exchange {when}",
    "co.pulse.neverTouched": "Never contacted",
    "co.pulse.owner": "Owner",
    "co.pulse.strongestLead": "Way in",
    "co.pulse.strengthTail.one": "\u2014 the only contact here",
    "co.pulse.strengthTail.other": "\u2014 of {count} contacts here",
    "co.owner.notInRoster": "Current owner (no longer in the user list)",
    "co.pulse.unowned": "Unassigned",
    "co.since.first": "You are opening this account for the first time.",
    "co.partial": "Some of this page could not be loaded, so it may not show everything on this account.",
    "evidence.explain": 'Where "{value}" came from',
    "evidence.fullHistory": "Full history",
    "co.section.unavailable": "Could not be loaded \u2014 this may not be the whole picture",
    "finance.title": "Finance",
    "finance.titleHistorical": "Finance \xB7 historical",
    "finance.none": "Nothing recorded.",
    "finance.noConnection": "No financial source connected \u2014 connect one to see what this customer has been invoiced and whether they pay on time",
    "finance.unmapped": "Connected, but this company is not matched to a customer in the accounting system yet",
    "finance.netInvoiced": "Net invoiced \xB7 12 months",
    "finance.openBalance": "Open",
    "finance.overdue": "Overdue",
    "finance.behaviour": "Payment behaviour",
    "finance.medianAfterDue": "Typically {days} days after due",
    "finance.medianEarly": "Typically {days} days early",
    "finance.col.invoice": "Invoice",
    "finance.col.issued": "Issued",
    "finance.col.due": "Due",
    "finance.col.paid": "Paid",
    "finance.paidDaysLate": "{days} days late",
    "finance.overdueDays": "{days} days overdue",
    "finance.col.amount": "Amount",
    "finance.col.status": "Status",
    "finance.unnumbered": "No number",
    "finance.moreInvoices": "More invoices in the accounting system",
    "finance.connect": "Connect finance",
    "finance.syncedFrom": "From {provider} \xB7 synced {when}",
    "finance.fromNeverSynced": "From {provider} \xB7 not yet synced",
    "finance.status.draft": "Draft",
    "finance.status.open": "Open",
    "finance.status.partiallyPaid": "Part paid",
    "finance.status.paid": "Paid",
    "finance.status.overdue": "Overdue",
    "finance.status.disputed": "Disputed",
    "finance.status.credited": "Credited",
    "finance.status.void": "Void",
    "commercial.closes": "closes {when}",
    "commercial.lastOffer": "Last offer \xB7 {deal}",
    "commercial.offerUnnumbered": "Offer",
    "commercial.validUntil": "valid until {when}",
    "commercial.offer.draft": "Draft",
    "commercial.offer.sent": "Sent",
    "commercial.offer.accepted": "Accepted",
    "commercial.offer.rejected": "Rejected",
    "commercial.offer.expired": "Expired",
    "commercial.offer.superseded": "Superseded",
    "co.coverage.contacts": "{count} contacts",
    "co.coverage.contactsAtLeast": "{count}+ contacts",
    "co.coverage.untried": "{count} never written to",
    "co.coverage.gaps": "{count} role gaps",
    "co.section.restricted": "Hidden \u2014 your role cannot read this",
    "co.section.unsupported": "Not available in this mode \u2014 the connected system does not hold it",
    "co.section.failed": "This section did not load.",
    "co.section.retry": "Try again",
    "co.section.stale": "Last known values \u2014 not refreshed since",
    "co.section.staleAsOf": "Last known values, as of {when}",
    "co.section.partial": "Showing part of the list",
    "co.section.partialCount": "{count} more not shown",
    "co.next.title": "Next steps",
    "co.next.empty": "No open task on this account.",
    "co.next.overdue": "Overdue",
    "co.next.due": "Due {when}",
    "co.next.undated": "No date",
    "co.next.done": "Mark done",
    "co.next.assignee": "Assignee",
    "co.people.title": "People",
    "co.people.empty": "No contact linked to this account yet.",
    "co.people.singleThread": "One contact only \u2014 the account is single-threaded",
    "co.people.consentGranted": "May contact",
    "co.people.consentWithdrawn": "Withdrawn",
    "co.people.consentUnknown": "No consent on file",
    "co.brief.title": "The account, in short",
    "co.brief.unavailable": "The account reading could not be loaded, so this is not the whole picture.",
    "co.brief.empty": "There is not enough on this account yet to read anything from it.",
    "co.brief.rewrite": "Write it again",
    "co.brief.rewriting": "Writing\u2026",
    "co.brief.by.model": "Written by Margince",
    "co.brief.by.deterministic": "Assembled from your records",
    "co.brief.generatedAt": "as of {when}",
    "co.growthFit.title": "What they are worth to you",
    "co.growthFit.unavailable": "This assessment could not be read. Nothing about the company has changed.",
    "co.growthFit.reassess": "Assess it again",
    "co.growthFit.reassessing": "Assessing\u2026",
    "co.growthFit.band.strong": "Strong fit",
    "co.growthFit.dim.industryFit": "Industry fit",
    "co.growthFit.dim.companySize": "Company size",
    "co.growthFit.dim.transformationNeed": "Transformation need",
    "co.growthFit.dim.access": "Access",
    "co.growthFit.band.moderate": "Moderate fit",
    "co.growthFit.band.weak": "Weak fit",
    "co.growthFit.band.unknown": "Not enough to judge",
    "co.growthFit.completeness": "{present} of {expected} inputs recorded",
    "co.growthFit.missing": "Still missing: {inputs}.",
    "co.growthFit.capped": "Held back: {reason}.",
    "co.growthFit.nextStep": "Next: {step}.",
    "co.growthFit.positive": "What argues for them",
    "co.growthFit.negative": "What argues against them",
    "co.growthFit.whitespace": "What they do not buy from you yet",
    "co.growthFit.objections": "What they are likely to push back with",
    "co.growthFit.angle": "Suggested approach",
    "co.writeEmail": "Write email",
    "co.dossier.title": "What this company is",
    "co.dossier.unavailable": "This description could not be read. Nothing about the company has changed.",
    "co.dossier.empty": "Nothing has been recorded about this company yet. Read their website, or fill in the profile below.",
    "co.dossier.stale": "Read over a month ago",
    "co.dossier.rewrite": "Write it again",
    "co.dossier.rewriting": "Writing\u2026",
    "co.dossier.section.summary": "In short",
    "co.dossier.section.products_services": "What they sell",
    "co.dossier.section.markets": "Where and to whom",
    "co.dossier.section.buying_center": "Who decides",
    "co.dossier.section.differentiation": "What sets them apart",
    "co.dossier.section.firmographics": "Size, age and registration",
    "co.evidence.unavailable": "This receipt could not be read. The record itself is unchanged.",
    "co.evidence.producedBy": "recorded by {who}",
    "co.evidence.retrievedAt": "Read {when}",
    "co.evidence.verifiedAt": "Confirmed by a person {when}",
    "co.evidence.confidence": "The model was {percent}% confident",
    "co.evidence.gaps": "Not recorded: {fields}.",
    "co.evidence.kind.site_read": "Read from their website",
    "co.evidence.kind.connector": "From a connected system",
    "co.evidence.kind.human": "Entered by a person",
    "co.evidence.kind.migration": "Imported",
    "co.evidence.kind.rule": "Derived",
    "co.brief.cite.deal": "deal",
    "co.brief.cite.activity": "activity",
    "co.brief.cite.person": "contact",
    "co.brief.cite.organization": "account",
    "co.brief.cite.fact": "fact",
    "co.brief.cite.profile_field": "profile field",
    // Several sources of one kind that have no screen to open collapse into one
    // counted chip, rather than a run of identical labels.
    "co.brief.cite.deal.many": "{count} deals",
    "co.brief.cite.activity.many": "{count} activities",
    "co.brief.cite.person.many": "{count} contacts",
    "co.brief.cite.organization.many": "{count} accounts",
    "co.brief.cite.fact.many": "{count} facts",
    "co.brief.cite.profile_field.many": "{count} profile fields",
    "approval.kind.advance_deal": "Move a deal forward",
    "approval.kind.close_date_correction": "Correct a close date",
    "approval.kind.deal_follow_up": "Add a follow-up on a deal",
    "approval.kind.promote_lead": "Promote a lead",
    "approval.kind.archive_record": "Archive a record",
    "approval.kind.merge_records": "Merge two records",
    "approval.kind.share_record": "Share a record",
    "approval.kind.update_record": "Update a record",
    "approval.kind.create_record": "Create a record",
    "approval.kind.send_email": "Send an email",
    "approval.kind.book_meeting": "Book a meeting",
    "approval.kind.send_offer": "Send an offer",
    "approval.kind.quota_release": "Let an agent continue",
    "approval.kind.coldstart": "Fill in a new account",
    "approval.kind.enrich": "Enrich from the web",
    "approval.kind.deepread": "Read the company site",
    "approval.kind.linkedin_match": "LinkedIn match",
    "approval.kind.site_lead": "Add a person found on the site",
    "approval.kind.capture_counterparty": "Add someone from your mail",
    "approval.kind.org_name_promotion": "Rename an account",
    "approval.kind.lifecycle_change": "Account stage",
    "approval.kind.fx_rate_proposal": "Refresh exchange rates",
    "approval.kind.ai_model_rate_proposal": "Refresh model prices",
    "co.assistant.title": "Ask about this account",
    "co.assistant.aiTag": "AI-assisted",
    "co.decisions.open": "Review {count} waiting",
    "co.decisions.title": "Decisions waiting",
    "co.decisions.group": "{count} \xD7 {kind}",
    "co.decisions.empty": "Nothing is waiting on a decision here.",
    "co.ask.title": "Ask Margince",
    "co.ask.q.whats_open": "What's open here?",
    "co.ask.q.meeting_prep": "Prep me for a meeting",
    "co.ask.q.whats_changed": "What's changed recently?",
    "co.ask.nothing": "Nothing here that you can see would answer that.",
    "co.ask.failed": "That question could not be answered \u2014 try it again.",
    "co.suggest.title": "Worth doing next",
    "co.suggest.kind.no_reply": "No reply",
    "co.suggest.kind.stalled_deal": "Stalled deal",
    "co.suggest.kind.no_next_step": "Nothing scheduled",
    "co.suggest.kind.lifecycle_conflict": "Record disagrees",
    "co.suggest.more": "{count} more not shown here.",
    "co.suggest.dismiss": "Not now",
    "co.suggest.dismissFailed": "That could not be dismissed \u2014 it is still showing for you",
    "co.suggest.viewTasks": "View tasks",
    "co.suggest.commitment.overdueCount": "{count} overdue",
    "co.suggest.commitment.openCount": "{count} open",
    "co.suggest.commitment.overdueAtLeast": "{count}+ overdue",
    "co.suggest.commitment.openAtLeast": "{count}+ open",
    "co.deals.title": "Deals",
    "co.deals.empty": "No open deal on this account.",
    "co.deals.wonLifetime": "Won to date",
    "co.deals.lostCount": "{count} lost",
    "co.deals.noStage": "No stage",
    "co.commercial.title": "Commercial",
    "co.commercial.lostFigure": "Lost deals",
    "co.commercial.allDeals": "All deals",
    "co.commercial.truncated": "This account has more open deals than fit here. Open All deals to see the rest.",
    "co.connections.title": "Connections",
    "co.connections.empty": "Nothing linked to this account yet.",
    "co.connections.ourSide": "Your side",
    "co.connections.theirSide": "At this account",
    "co.connections.expand": "See it larger",
    "co.connections.collapse": "Close",
    "co.connections.introPath": "Route in",
    "co.connections.more": "{count} more not shown here.",
    "co.connections.withheld": "Hidden from you: {groups}",
    "co.connections.rel.employment": "works here",
    "co.connections.rel.has_deal": "open deal",
    "co.connections.rel.deal_stakeholder": "stakeholder on a deal",
    "co.connections.rel.parent": "parent company",
    "co.connections.rel.child": "subsidiary",
    "co.connections.rel.partner_of.counterparty": "partner on this account",
    "co.connections.rel.partner_of.owner": "this account is their partner",
    "co.connections.rel.referred_by.counterparty": "referred this account",
    "co.connections.rel.referred_by.owner": "referred by this account",
    "co.connections.rel.co_sell_with": "co-selling",
    "co.connections.rel.owns": "owns this account",
    "co.connections.rel.in_contact_with": "in contact",
    "co.connections.noSignal": "no signal yet",
    "linkedinImport.title": "LinkedIn connections",
    "linkedinImport.sub": "Import your own export to see who your team already knows",
    "linkedinImport.explainer": "LinkedIn gives you a Connections.csv under Settings \u2192 Data privacy \u2192 Get a copy of your data. Uploading it here shows who on your team already knows someone at an account. The connections do NOT become contacts: they never appear in search, lists or contact pages, and nobody can write to or email them.",
    "linkedinImport.profileLabel": "Your LinkedIn profile URL",
    "linkedinImport.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "linkedinImport.saveProfile": "Save profile",
    "linkedinImport.connectedNote": "Connected. Imported connections are attributed to this profile, so the CRM can say which colleague knows someone rather than that \u201Cthe company\u201D does.",
    "linkedinImport.notConnectedNote": "Not connected yet. Adding your profile URL attributes any connections you import to you by name.",
    "linkedinImport.whichFile": "The file you want is Connections.csv \u2014 the export archive holds a dozen others.",
    "linkedinImport.choose": "Choose Connections.csv",
    "linkedinImport.noMatchesYet": "No matches yet, which is normal on a new workspace: your connections are matched against contacts the CRM knows, and those arrive as your mail is read. This runs again every hour, so matches appear as the CRM fills up.",
    "linkedinImport.working": "Reading your export\u2026",
    "linkedinImport.imported": "Connections imported",
    "linkedinImport.confirmed": "Matched to a contact",
    "linkedinImport.suggested": "Awaiting your confirmation",
    // The review queue and the reach table (ADR-0078 §2.1b).
    "linkedinReach.title": "Where your network reaches",
    "linkedinReach.sub": "Accounts on file where you already know somebody, most connections first.",
    "linkedinReach.empty": "None of your connections work at an account on file yet.",
    "linkedinReach.allUnresolved": "All {unresolved} of your connections work somewhere that is not an account on file yet.",
    "linkedinReach.account": "Account",
    "linkedinReach.connections": "You know",
    "linkedinReach.onFile": "Already contacts",
    "linkedinReach.onFileOf": "{onFile} of {total}",
    "linkedinReach.footnote": "Showing {shown} of {total} accounts. {unresolved} connections work somewhere that is not an account on file yet.",
    "linkedinImport.skipped": "Rows skipped (no usable name)",
    "co.connections.group.contacts": "contacts",
    "co.connections.group.deals": "deals",
    "co.connections.group.intro_path": "the warm intro",
    "co.connections.group.our_side": "who here is connected",
    "co.signals.title": "Signals",
    "co.signals.empty": "No open signal on this account.",
    "co.chronology.label": "What to show in the timeline",
    "co.chronology.activities": "Activities",
    "co.chronology.changes": "Changes",
    "co.chronology.all": "All",
    "co.chronology.changesEmpty": "No field on this record has been changed since it was created.",
    "co.chronology.allEmpty": "Nothing has happened on this account yet.",
    "co.chronology.truncated": "Older entries are not shown here \u2014 there are more of both kinds than this view can put in order. Pick Activities or Changes to read further back.",
    "co.chronology.truncatedActivities": "This account has more activities than fit here. Only the most recent ones are listed.",
    "timeline.sent": "Sent",
    "timeline.received": "Received",
    "timeline.textMore": "Read it",
    "timeline.textLess": "Show less",
    "co.profileField.display_name": "Company name",
    "co.profileField.offer_summary": "What they sell",
    "co.profileField.icp": "Who they sell to",
    "co.profileField.buying_center": "Who decides there",
    "co.profileField.value_proposition": "What they promise",
    "co.profileField.usp": "How they differentiate",
    "co.profileField.customer_pains": "Pain they solve",
    "co.profileField.desired_outcomes": "Outcome they promise",
    "co.profileField.buying_intents": "What triggers a purchase",
    "co.profileField.common_objections": "Objections they meet",
    "co.profileField.sales_motion": "How they sell",
    "co.profileField.legal_name": "Registered legal name",
    "co.profileField.registered_address": "Registered address",
    "co.profileField.register_vat": "Register / VAT ID",
    "co.profileField.industry": "Industry",
    "co.profileField.history": "History",
    "co.profile.title": "Company profile",
    "co.reach.window": "Contact status for the last 90 days",
    "co.reach.answered": "Answered",
    "co.reach.silent": "No reply",
    "co.reach.untried": "Not approached",
    "co.role.set": "Set role",
    "co.role.setOn": "What is {name} on this deal?",
    "co.role.explain": "The champion argues for you when you are not in the room. The economic buyer signs. Naming both is what turns a list of contacts into a picture of the decision.",
    "co.role.onDeal": "On which deal",
    "co.role.role": "Role",
    "co.role.champion": "champion",
    "co.role.economic_buyer": "economic buyer",
    "co.role.blocker": "blocker",
    "co.role.influencer": "influencer",
    "co.role.user": "end user",
    "co.people.missing": "No {roles} is named on the open deal yet \u2014 set one on the contact who is.",
    "co.people.untriedHint": "{count} people here have never been approached.",
    "co.people.untriedHintOne": "One person here has never been approached.",
    "co.evidence.extractedUnconfirmed": "AI extracted \xB7 not yet confirmed",
    "co.evidence.previous": "Previous claim",
    "co.evidence.next": "Next claim",
    "co.evidence.title": "Where this came from",
    "co.relationships.title": "Linked people and companies",
    "co.tools.title": "Data & tools",
    "co.prep.title": "Before you talk to them",
    "co.prep.sparse": "There is barely any history on this account yet, so there is nothing to prepare from.",
    "co.prep.withheld": "Parts of this account are hidden from you, so this reading is incomplete.",
    "co.read.lastTouch": "Last contact was {days} days ago.",
    "co.read.lastTouchOne": "Last contact was yesterday.",
    "co.read.neverTouched": "Nobody has ever been in contact with anyone at this account.",
    "co.read.newActivityOne": "One new item since your last visit.",
    "co.read.newActivityMany": "{count} new items since your last visit.",
    "co.read.dealMovedOne": "One deal moved stage since your last visit.",
    "co.read.dealMovedMany": "{count} deals moved stage since your last visit.",
    "co.read.unansweredOne": "You have written to one contact here in the last {days} days and had no reply.",
    "co.read.unansweredMany": "You have written to {count} contacts here in the last {days} days and none has replied.",
    "co.read.noContacts": "You do not know anyone at this account yet.",
    "co.read.singleThread": "Only {name} has email, calls or meetings recorded in the last {days} days.",
    "co.read.oneContact": "{name} is your only way into this account.",
    "co.read.noChampion.one": "No champion is named on the open deal.",
    "co.read.noChampion.other": "No champion is named on any of the open deals.",
    "co.read.stalled": "{name} has stalled.",
    "co.read.noOpenDeal": "No open deal, and nothing won here yet.",
    "co.read.noOpenDealCustomer": "No open deal right now, though this account has bought before.",
    "co.read.overdueOne": "Overdue: {subject}",
    "co.read.overdueMany": "{count} commitments here are overdue.",
    "co.read.noNextStep": "Nothing is scheduled next on this account.",
    "co.factField.founded_year": "Founded",
    "co.factField.employee_range": "Employees",
    "co.factField.phone": "Phone",
    "co.factField.contact_email": "Contact email",
    "co.factField.location": "Location",
    "co.factField.service": "Service",
    "co.factField.product": "Product",
    "co.factField.capability": "Capability",
    "co.factField.served_industry": "Serves",
    "co.factField.company_size": "Size",
    "co.factField.geography": "Geography",
    "co.factField.language": "Language",
    "co.factField.certification": "Certification",
    "co.factField.partner": "Partner",
    "co.factField.named_customer": "Customer",
    "co.factField.technology": "Technology",
    "co.factField.quantified_outcome": "Result",
    "co.facts.showAll": "Show all {count}",
    "co.facts.showLess": "Show fewer",
    "co.facts.title": "Quick facts",
    "co.tags.lists": "Lists",
    "co.tags.tags": "Tags",
    "co.tags.noLists": "Not on any list.",
    "co.tags.noTags": "No tags applied.",
    "co.deal.new": "New deal",
    "co.tags.apply": "Add tag",
    "co.tags.pick": "Tag name",
    "co.lists.add": "Add to list",
    "co.lists.pick": "List name",
    "co.recent.title": "Recent activity",
    "co.recent.empty": "Nothing logged with them yet.",
    "co.recent.viewHistory": "View history",
    "co.tags.title": "Lists & tags",
    "co.tags.empty": "Not on any list, and no tags applied.",
    "co.timeline.filterKind": "Filter by type",
    "co.timeline.filterAll": "All types",
    "co.timeline.filterPerson": "Filter by person",
    "co.timeline.allPeople": "Everyone",
    "co.timeline.via": "About",
    "co.timeline.empty": "Nothing logged on this account yet.",
    "co.overlayFallback": "This account is served from the connected system of record, so the company view is not assembled here. Open it in that system to see the full picture.",
    "org.firmographics": "Firmographics",
    "org.domains": "Domains",
    "org.firmographicsEmpty": "Nothing read yet \u2014 grounded profile fields appear here once a site read confirms them.",
    "org.facts": "Facts read from the site",
    "org.factCategory.company": "Company",
    "org.factCategory.offering": "Offering",
    "org.factCategory.market": "Market",
    "org.factCategory.signal": "Signals",
    "lead.score": "Score",
    "lead.status": "Status",
    "lead.segregated": "leads live apart from the contact graph until promoted",
    "lead.promote": "Promote to contact",
    "lead.promoteIneligible": "needs an email and an open status",
    "lead.filterStatus": "Status",
    "lead.filterStatusAll": "All statuses",
    "lead.statusNew": "New",
    "lead.statusWorking": "Working",
    "lead.statusPromoted": "Promoted",
    "lead.statusDisqualified": "Disqualified",
    "lead.disqualified": "Disqualified",
    "lead.status.new": "New",
    "lead.status.working": "Working",
    "lead.setStatus": "Status",
    "lead.explainScore": "Explain this score",
    "lead.scoreOverridden": "Human override: {reason}",
    "lead.machineScore": "Machine score was {score}",
    "lead.overrideScore": "Override score",
    "lead.clearOverride": "Clear override",
    "lead.overrideReason": "Reason",
    "lead.machineComputed": "Machine-computed score",
    "lead.owner": "Owner: {owner}",
    "lead.ownerYou": "you",
    "lead.overriddenBadge": "overridden",
    "lead.unassigned": "Unassigned",
    "lead.assignToMe": "Assign to me",
    "lead.saveOverride": "Save override",
    "lead.overrideScoreValue": "Score",
    "lead.promoteDialog": "Promote to contact",
    "lead.trigger": "Promotion trigger",
    "lead.trigger.inboundReply": "Inbound reply",
    "lead.trigger.meetingBooked": "Meeting booked",
    "lead.trigger.meetingHeld": "Meeting held",
    "lead.trigger.humanQualify": "Human qualified",
    "lead.evidenceNote": "Evidence note (optional)",
    "lead.promoteConfirm": "Promote",
    "deals.viewBoard": "Board",
    "deals.viewTable": "Table",
    "deals.amount": "Value",
    "deals.lastSignal": "Last signal",
    "deals.lastSignalNone": "no signal yet",
    "deals.stage": "Stage",
    "deals.close": "Expected close",
    "deals.confirmAdvance": "Move to {stage}?",
    "deals.confirmTerminal": "This closes the deal as {status}. Confirm first \u2014 nothing happens until you do.",
    "deals.lostReason": "Lost reason",
    "deals.confirm": "Confirm",
    "deals.cancel": "Cancel",
    "deals.advanced": "Moved to {stage}",
    "deal.pendingApprovals": "Awaiting your confirmation",
    "deal.stakeholders": "Stakeholders",
    "deal.edit": "Edit deal",
    "deal.ownerKeep": "Keep current owner",
    "deal.ownerMe": "Assign to me",
    "deal.ownerUnassign": "Unassign",
    "deal.partnerOrg": "Partner organization",
    "deal.forecastCategory": "Forecast category",
    "deal.waitUntil": "Wait until",
    "deal.fxBase": "Base {value} \xB7 rate {rate} as of {date}",
    "deal.archive": "Archive deal",
    "deal.archiveConfirm": "Archiving removes this deal from the active pipeline. This cannot be undone from the UI.",
    "deal.reopen": "Reopen",
    "deal.reopenPick": "Move this deal back to an open stage",
    "deal.reopenConfirm": "Reopen",
    "deal.fcCommit": "Commit",
    "deal.fcBestCase": "Best case",
    "deal.fcPipeline": "Pipeline",
    "deal.fcOmitted": "Omitted",
    "deals.pipeline": "Pipeline",
    "deals.filterStalled": "Stalled only",
    "deals.filterOwnerMe": "My deals",
    "deals.filterPartnerSourced": "Partner-sourced",
    "deals.filterStageAll": "All stages",
    "deals.filterOrgAll": "All companies",
    "deals.filterStalledAll": "All deals",
    "deals.filterOwnerAll": "All owners",
    "deals.filterPartnerAll": "All sources",
    "deals.sortNewest": "Newest",
    "deals.sortClose": "Close date",
    "deals.sortAmount": "Largest",
    "deals.unit": "deals",
    "deals.capped": "Showing the deals loaded so far. Narrow the list to reach the rest.",
    "deal.offers": "Offers",
    "deal.newOffer": "New offer",
    "deal.offerNumber": "Offer #",
    "deal.offerRevision": "Rev.",
    "deal.offersEmpty": "No offers yet",
    "offer.revision": "Revision {revision}",
    "offer.backToDeal": "Back to deal",
    "offer.totals": "Totals",
    "offer.net": "Net",
    "offer.tax": "Tax",
    "offer.gross": "Gross",
    "offer.edit": "Edit header",
    "offer.currency": "Currency",
    "offer.buyerOrg": "Buyer organization",
    "offer.buyerOrgConfirm": "Buyer organization: {name}",
    "offer.template": "Template",
    "offer.validUntil": "Valid until",
    "offer.introText": "Intro text",
    "offer.termsText": "Terms text",
    "offer.lines": "Line items",
    "offer.addLine": "Add line",
    "offer.position": "Pos.",
    "offer.description": "Description",
    "offer.unit": "Unit",
    "offer.quantity": "Quantity",
    "offer.unitPrice": "Unit price",
    "offer.discountPct": "Discount %",
    "offer.taxRate": "Tax %",
    "offer.lineTotal": "Line total",
    "offer.unpriced": "unpriced \u2014 excluded from total",
    "offer.removeLine": "Remove",
    "offer.pickProduct": "Pick product",
    "offer.pickProductConfirm": "Product: {name}",
    "offer.send": "Send",
    "offer.sendConfirm": "Send this offer to the buyer?",
    "offer.sendBody": "The offer becomes read-only until the buyer responds.",
    "offer.accept": "Accept",
    "offer.acceptConfirm": "Mark this offer as accepted?",
    "offer.acceptBody": "The deal's amount and currency will be updated to match this offer.",
    "offer.reject": "Reject",
    "offer.rejectConfirm": "Mark this offer as rejected?",
    "offer.rejectReason": "Reason (optional)",
    "offer.regenerate": "Regenerate revision",
    "offer.aiDisclosureTitle": "AI-assisted disclosure",
    "offer.diffAdded": "{count} line(s) added",
    "offer.diffRemoved": "{count} line(s) removed",
    "offer.diffChanged": "{count} line(s) changed",
    "offer.renderPdf": "Render PDF",
    "offer.viewPdf": "View PDF",
    "offer.pdfUnavailable": "PDF rendering not available on this deployment.",
    "inbox.sub": "everything staged, waiting on your call \u2014 nothing runs without it",
    "inbox.expires": "expires {at}",
    "inbox.viaTool": "via {verb}",
    "inbox.approveEdited": "Approve edited",
    "inbox.reject": "Reject",
    "inbox.tab.pending": "Pending",
    "inbox.tab.decided": "Decided",
    "inbox.rejectReason": "Reason",
    "inbox.rejectReasonHint": "Shared with the person this was staged for.",
    "inbox.tokenTitle": "Approval token",
    "inbox.tokenOnce": "Copy it now \u2014 you'll only see this token once.",
    "inbox.copy": "Copy",
    "inbox.copied": "Copied",
    "inbox.tokenDone": "Done",
    "inbox.dismiss": "Dismiss",
    "inbox.versionSkew": "This record changed since it was staged \u2014 re-stage it before deciding.",
    "inbox.reRead": "Re-read",
    "inbox.alreadyDecided": "Already decided \u2014 nothing left to do here.",
    "inbox.expired": "Expired",
    "inbox.expiresIn": "expires in {countdown}",
    "inbox.detail": "Approval detail",
    "inbox.status.approved": "Approved",
    "inbox.status.rejected": "Rejected",
    "inbox.status.expired": "Expired",
    "home.brief": "Morning brief",
    "home.sub": "ranked from live signals \u2014 staged actions first",
    "home.staged": "Waiting on you",
    "home.stalled": "Stalled deals",
    "home.queue": "Today's queue",
    "home.asOf": "as of {at}",
    "home.refresh": "Refresh brief",
    "home.refreshing": "Ranking\u2026",
    "home.generate": "Generate my first brief",
    "home.noneTitle": "No brief yet",
    "home.noneBody": "Your morning brief ranks the deals worth your first hour \u2014 winnability, revenue, timing, momentum, and warmth, each factor with its evidence. Generate the first run once you have open deals.",
    "home.honestShort": "Only {count} deals cleared the bar \u2014 the queue is never padded.",
    "home.overflow": "{shown} of {count} qualifying deals \u2014 the honest-short top slice.",
    "home.quietRun": "Nothing cleared the bar this morning. No invented urgency \u2014 enjoy the quiet.",
    "home.act": "Done",
    "home.dismiss": "Dismiss",
    "home.actedState": "acted",
    "home.dismissedState": "dismissed",
    "home.why": "Why this ranks",
    "home.evidence": "{count} evidence rows",
    "home.evidenceOne": "1 evidence row",
    "home.score": "score {pct}%",
    "home.openDeal": "Open deal",
    "home.factorWinnability": "Winnability",
    "home.factorRevenue": "Revenue",
    "home.factorTiming": "Timing",
    "home.factorMomentum": "Momentum",
    "home.factorWarmth": "Warmth",
    "home.digest": "Overnight capture",
    "home.digestFor": "digest for {date}",
    "home.digestSynced": "Emails synced",
    "home.digestPeople": "People created",
    "home.digestOrgs": "Companies created",
    "home.digestApprovals": "Approvals pending",
    "home.digestDedupe": "Duplicates to review",
    "home.digestClassify": "Classified overnight: {commitments} commitments \xB7 {meetings} meetings \xB7 {noise} noise",
    "enrich.title": "Read from the website",
    "enrich.sub": "evidence-or-omit \u2014 fills only empty fields, and only after your approval",
    "enrich.cta": "Read now",
    "enrich.reading": "Reading\u2026",
    "enrich.staged": "Staged \u2014 nothing written yet. Accept it in your inbox; only empty fields fill.",
    "enrich.toInbox": "Open inbox",
    "enrich.from": "read from {url}",
    "deepread.title": "Read the full site",
    "deepread.sub": "Reads up to 12 pages of the company's website. Findings are staged for your review \u2014 nothing is written until you accept.",
    "deepread.cta": "Read full site",
    "deepread.starting": "Starting\u2026",
    "deepread.unavailable": "Site reading is not configured on this server.",
    "deepread.statusQueued": "Queued",
    "deepread.statusDeferred": "Waiting for AI budget",
    "deepread.statusRunning": "Reading\u2026",
    "deepread.statusDone": "Done",
    "deepread.statusPartial": "Stopped early",
    "deepread.statusFailed": "Failed",
    "deepread.statusCancelled": "Cancelled",
    "deepread.resumesAt": "Resumes automatically {when}.",
    "deepread.pagesSoFar.one": "{count} page read so far",
    "deepread.pagesSoFar.other": "{count} pages read so far",
    "deepread.stoppedEarly": "Stopped early: {reason}",
    "deepread.stopBudget": "model budget",
    "deepread.stopPageCap": "page cap",
    "deepread.stopByteCap": "byte cap",
    "deepread.stopDeadline": "deadline",
    "deepread.factCount.one": "{count} evidenced fact staged",
    "deepread.factCount.other": "{count} evidenced facts staged",
    "deepread.pagesRead": "Pages read",
    "deepread.skippedPages": "Pages skipped",
    "deepread.skipRobots": "robots.txt",
    "deepread.skipOffDomain": "off domain",
    "deepread.skipPageCap": "page cap",
    "deepread.skipByteCap": "byte cap",
    "deepread.skipUnreadable": "unreadable",
    "deepread.proposals": "{count} proposals waiting for your review",
    "deepread.proposalsOne": "1 proposal waiting for your review",
    "deepread.kindHome": "Home",
    "deepread.kindImpressum": "Impressum",
    "deepread.kindAbout": "About",
    "deepread.kindTeam": "Team",
    "deepread.kindServices": "Services",
    "deepread.kindProducts": "Products",
    "deepread.kindContact": "Contact",
    "deepread.kindOther": "Other",
    "create.cancel": "Cancel",
    "create.multiselect.required": "Required \u2014 select at least one.",
    "create.save": "Create",
    "create.saving": "Creating\u2026",
    "create.contact": "New contact",
    "create.company": "New company",
    "create.lead": "New lead",
    "create.deal": "New deal",
    "create.fullName": "Full name",
    "create.firstName": "First name",
    "create.lastName": "Last name",
    "create.personTitle": "Title",
    "create.email": "Email",
    "create.phone": "Phone",
    "create.linkedin": "LinkedIn",
    "create.linkedinUrl": "LinkedIn URL",
    "create.candidateOrgKey": "Candidate org key",
    "create.displayName": "Company name",
    "create.legalName": "Legal name",
    "create.industry": "Industry",
    "create.sizeBand": "Company size",
    "create.addressLine1": "Street and number",
    "create.addressLine2": "Address line 2",
    "create.city": "City",
    "create.region": "State / region",
    "create.postalCode": "Postal code",
    "create.country": "Country (ISO-3166, e.g. DE)",
    "create.domain": "Primary domain",
    "create.companyName": "Company",
    "create.dealName": "Deal name",
    "create.amount": "Value",
    "create.currency": "Currency",
    "create.stage": "Stage",
    "create.organization": "Company",
    "create.expectedClose": "Expected close",
    "field.unset": "Not set",
    "field.addEmail": "Add email",
    "field.addPhone": "Add phone",
    "field.addDomain": "Add domain",
    "field.addLegalName": "Add legal name",
    "field.addIndustry": "Add industry",
    "field.addLinkedinUrl": "Add LinkedIn URL",
    "field.domain": "Domain",
    "field.domainRequired": "A domain cannot be cleared here \u2014 use the full editor to remove one.",
    "field.emailType": "Type",
    "field.emailWork": "Work",
    "field.emailPersonal": "Personal",
    "field.emailOther": "Other",
    "field.phoneType": "Type",
    "field.phoneWork": "Work",
    "field.phoneMobile": "Mobile",
    "field.phoneHome": "Home",
    "field.phoneOther": "Other",
    "field.primary": "Primary",
    "field.removeRow": "Remove",
    "field.yes": "Yes",
    "field.no": "No",
    "dedupe.viewExisting": "View existing record",
    "today.title": "Today on this account",
    "today.loading": "Reading the account\u2026",
    "today.failed": "This could not be assembled. The rest of the page still shows what it could read.",
    "today.quiet": "Nothing here needs you today.",
    "today.withheld": "Hidden from you: {sections}. This list is assembled without them.",
    "today.nature.fact": "Fact",
    "today.nature.assessment": "Assessment",
    "today.nature.recommendation": "Suggested",
    "today.source.nextSteps": "open tasks",
    "today.source.nextMeeting": "the calendar",
    "today.source.deals": "deals",
    "today.task.overdue": "Was due {when}",
    "today.task.due": "Due {when}",
    "today.task.undated": "No date set",
    "today.task.open": "Open task",
    "today.meeting.headline": "{subject} \u2014 {when}",
    "today.meeting.withWhen": "With {who} \xB7 {when}",
    "today.meeting.prepare": "Prepare meeting",
    "today.source.people": "the contacts",
    "today.source.standing": "whose move it is and the signals",
    "today.source.activities": "what was said",
    "today.commitment.overdueAtLeast": "{count}+ overdue",
    "today.commitment.openAtLeast": "{count}+ open",
    "today.route.ofThoseShown": "of the contacts shown",
    "today.tile.signal": "Worth knowing",
    "today.tile.commitment": "Next commitment",
    "today.tile.meeting": "Next meeting",
    "today.tile.route": "Best route",
    "today.tile.lastInteraction": "Last exchange",
    "today.tile.risk": "Risk",
    "today.commitment.overdueCount": "{count} overdue",
    "today.commitment.openCount": "{count} open",
    "today.commitment.due": "Due {when}",
    "today.commitment.overdue": "Overdue since {when}",
    "today.commitment.undated": "No due date",
    "today.route.headline": "{colleague} \u2192 {contact}",
    "today.route.remainder": "{count} other colleagues have written to them",
    "today.draft.to": "Draft follow-up to {name}",
    "today.draft.act": "Draft",
    "evidence.confirm": "Confirm",
    "evidence.correct": "Correct",
    "evidence.save": "Save",
    "evidence.saving": "Saving\u2026",
    "evidence.cancel": "Cancel",
    "evidence.correctedValue": "Corrected value",
    "evidence.confirmedAt": "Confirmed by a person {when}",
    "evidence.humanSet": "Set by a person",
    "co.routes.untried": "Untried \u2014 nobody here has written to them",
    "co.routes.more": "+{count} more",
    "acctCoverage.open": "Compare coverage",
    "acctCoverage.title": "Who covers this account",
    "acctCoverage.contact": "Contact",
    "acctCoverage.findContact": "Find a contact",
    "acctCoverage.untried": "Untried",
    "acctCoverage.noMatch": "No contact matches that.",
    "acctCoverage.columnCap": "Showing {cap} colleagues \u2014 deselect one to add another.",
    "acctCoverage.partial": "This grid was built from a partial read, so a blank cell may mean the read stopped short rather than that nobody has tried.",
    "acctCoverage.noneButPartial": "Nobody connected was returned, but the read was capped \u2014 this is not a claim that nobody covers this account.",
    "acctCoverage.noneAtAll": "Nobody here has exchanged messages with anyone at this company yet.",
    "docs.title": "Documents",
    "docs.empty": "No documents on this account yet.",
    "docs.noneInCategory": "No documents of that kind on this account.",
    "docs.pinned": "Pinned",
    "docs.download": "Download",
    "docs.scanning": "Scanning \u2014 not yet downloadable",
    "docs.blocked": "Blocked by the scanner",
    "docs.category.all": "All",
    "docs.category.contract": "Contract",
    "docs.category.offer": "Offer",
    "docs.category.legal": "Legal",
    "docs.category.email": "Email attachment",
    "docs.category.other": "Other",
    "docs.state.draft": "Draft",
    "docs.state.current": "Current",
    "docs.state.final": "Final",
    "docs.state.superseded": "Superseded",
    "log.title": "Log activity",
    "log.addTask": "Add task",
    "log.sub": "a note or task, straight onto this timeline",
    "log.kind": "Type",
    "log.kindNote": "Note",
    "log.kindTask": "Task",
    "log.subject": "Subject",
    "log.body": "Details",
    "log.dueAt": "Due date",
    "log.save": "Log",
    "log.saving": "Logging\u2026",
    "compose.reply": "Reply",
    "compose.relink": "Relink",
    "compose.draftWithAi": "Draft with AI",
    "compose.drafting": "Drafting\u2026",
    "compose.discardDraft": "Discard draft",
    "compose.discardDraftHint": "Tells your Voice DNA this draft missed. The generated text is never kept.",
    "compose.aiDisclosureTitle": "AI-assisted draft",
    "compose.aiDisclosureFallback": "This draft was produced by AI. Read it and edit it before you send.",
    "compose.voiceVersion": "Built from your corpus \xB7 v{n}",
    "compose.provisional": "Provisional voice",
    "compose.provisionalHint": "Your Voice DNA is still being built. It already shapes this draft exactly as a finished one would \u2014 nothing is held back.",
    "compose.intent": 'Steer the draft (optional), e.g. "polite follow-up"',
    "compose.to": "To",
    "compose.cc": "Cc",
    "compose.subject": "Subject",
    "compose.noGroundableRecipient": "No contact on this account yet \u2014 write the message yourself, or add a contact first",
    "compose.draftTo": "Draft to",
    "compose.draftToUnset": "Choose a contact",
    "compose.relatedTo": "Related to",
    "compose.relatedToNone": "The account in general",
    "compose.basedOn": "Based on: {inputs}",
    "compose.whyThisDraft": "Why this draft?",
    "compose.body": "Body",
    "compose.purpose": "Consent purpose",
    "compose.purposeHint": "The send is allowed only if every recipient has granted consent for this purpose.",
    "compose.send": "Send",
    "compose.sendConfirmTitle": "Send this email?",
    "compose.sendBody": "You are sending this email now. This is an outbound, irreversible action.",
    "compose.sendMessageConfirmTitle": "Send this message?",
    "compose.sendMessageBody": "You are sending this message now. This is an outbound, irreversible action.",
    "compose.consentBlockedTitle": "Send blocked \u2014 no consent",
    "compose.consentBlocked": "A recipient has not granted consent for this purpose, so the send was suppressed (default-deny).",
    "compose.consentGoto": "Review consent",
    "compose.draftUnavailable": "AI drafting is unavailable (the model is not configured). You can still write the email yourself.",
    "compose.sendUnavailable": "Sending is unavailable (no mailer is configured).",
    "compose.mailboxNotSendCapable": "Your mailbox is connected for capture but was never granted permission to send. Reconnect it and approve sending \u2014 a mailbox connected before sending existed cannot be upgraded in place.",
    "compose.mailboxNotSendCapableGoto": "Reconnect your mailbox",
    "compose.sharedUnsubscribeToken": "A message carrying an unsubscribe link reaches one addressee at a time, because that link is the recipient's own consent record. Send it once per recipient, with no Cc.",
    "compose.multiRecipientWarning": "This purpose carries an unsubscribe link, so a send to more than one addressee will be refused. Send it once per recipient, with no Cc.",
    "compose.relinkTitle": "Relink this activity",
    "compose.relinkTarget": "Search a person, organization, deal, or lead",
    "compose.relinkReplace": "Move instead of also-link",
    "compose.relinkReplaceHint": "Replaces the existing link of the same type rather than adding another.",
    "compose.relinkConfirm": "Relink",
    "compose.emptyRecipients": "Add at least one recipient.",
    "compose.removeRecipient": "Remove {recipient}",
    "compose.actionFailed": "The request failed. Please try again.",
    "tasks.overdue": "Overdue",
    "tasks.today": "Today",
    "tasks.upcoming": "Upcoming",
    "tasks.undated": "No due date",
    "tasks.complete": "Done",
    "tasks.snooze": "Snooze 1d",
    "tasks.detail": "Task",
    "tasks.isDone": "Completed",
    "tasks.logged": "Logged",
    "tasks.new": "New task",
    "tasks.subject": "Subject",
    "tasks.dueDate": "Due date",
    "tasks.remindAt": "Remind me at",
    "tasks.remind": "Remind me",
    "tasks.reminder": "Reminder",
    "tasks.setReminder": "Set reminder",
    "tasks.clearReminder": "Clear reminder",
    "reports.sub": "deals by stage \u2014 unweighted next to weighted",
    "reports.count": "Deals",
    "reports.unweighted": "Unweighted",
    "reports.weighted": "Weighted",
    "reports.planNote": "the executed plan and the rows this number reconciles to",
    "reports.reportDeals": "Deals by stage",
    "reports.reportForecast": "Forecast",
    "reports.reportOpenByCompany": "Open deals per company",
    "reports.forecastBanner": "Category totals are unweighted; the board's weighted figure is \u03A3(amount \xD7 stage probability) \u2014 two different numbers on purpose.",
    "reports.company": "Company",
    "reports.openDeals": "Open deals",
    "explain.sources": "Source rows",
    "explain.definition": "How this number is derived",
    "ai.sub": "bring your own agent \u2014 governed by the two-tier contract",
    "ai.fromPalette": "From the palette",
    "ai.tiers": "What an agent may do",
    "ai.tierAutoExecute": "Read & draft run instantly.",
    "ai.tierAutoExecuteDetail": "Lookups, summaries, drafts \u2014 visible, reversible, logged.",
    "ai.tierConfirmationRequired": "Write & send wait for you.",
    "ai.tierConfirmationRequiredDetail": "External sends and record changes stage into the inbox first.",
    "ai.connect": "Connect an agent",
    "ai.connectDetail": "Mint a passport in Settings and point any MCP-capable agent at your workspace. It reads only what you can see.",
    "ai.paletteHint": "Ask from anywhere with",
    "settings.identity": "You",
    "settings.preferences": "Preferences",
    "settings.preferencesSub": "Theme and language, for this browser.",
    "role.admin": "Admin",
    "role.manager": "Manager",
    "role.rep": "Rep",
    "role.readOnly": "Read-only",
    "role.ops": "Ops",
    "inlineChoice.change": "Change {field}",
    "inlineText.save": "Save",
    "inlineText.cancel": "Cancel",
    "rbac.masked": "Masked value",
    "settings.saved": "Saved.",
    "settings.passports": "Agent passports",
    "settings.passportsSub": "an agent acts as you, never above you \u2014 every call re-checks your RBAC",
    "passport.select": "Passport",
    "passport.noneOption": "No passport",
    "settings.passportsLendHint": "These are yours to lend. Connect an MCP client and it asks which one to hand over \u2014 the connection then carries exactly that passport's scopes.",
    "settings.passportLabel": "Agent name",
    "settings.mint": "Mint passport",
    "agents.connected": "Connected agents",
    "agents.connectedSub": "MCP clients holding their own credential, derived from a passport you lent",
    "agents.noneConnected": "No agent is connected yet.",
    "agents.connectedOn": "connected {date}",
    "agents.lentFrom": "lent from \u201C{label}\u201D",
    "agents.disconnect": "Disconnect",
    "agents.disconnectNamed": "Disconnect {client}",
    "agents.disconnected": "disconnected",
    "agents.lapsed": "credential expired",
    "agents.renewing": "renewing",
    "agents.renewsBy": "credential renews by {date}",
    "agents.expiredOn": "credential expired {date}",
    "agents.revokeGrant": "End connection",
    "agents.revokeGrantNamed": "End the connection to {client}",
    "agents.disconnectConfirm": "This ends the whole connection, not just one credential: the agent loses access on its next call and cannot renew. Reconnecting means lending a passport again.",
    "agents.connectHow": "Connect an agent",
    "agents.connectSteps": "Mint a passport above, then run one of these. The client registers itself and brings you back here to choose which passport to lend.",
    "agents.connectAntigravityPath": "Antigravity has no add command \u2014 put that block in ~/.gemini/config/mcp_config.json.",
    "agents.connectorOff": "The MCP connector is off for this installation.",
    "agents.connectorOffDetail": "No agent can connect until an operator enables it. Your passports still work as REST credentials.",
    "settings.tokenOnce": "Copy it now \u2014 you'll only see this token once.",
    "settings.token": "token",
    "settings.autonomy": "Autonomy tiers",
    "settings.autonomySub": "what runs instantly vs. what waits in the inbox",
    "settings.tierRead": "Read, summarize, draft \u2014 runs instantly, fully logged.",
    "settings.tierSend": "Send email, book meetings, change records \u2014 waits for your approval.",
    "settings.tierAdvance": "Advance a deal stage \u2014 always confirm-first.",
    "settings.locked": "locked",
    "settings.purposes": "Consent purposes",
    "settings.created": "created {date}",
    "settings.expires": "expires {date}",
    "settings.revoked": "revoked",
    "settings.revoke": "Revoke",
    "settings.revokeConfirm": "This passport's credential is invalidated immediately \u2014 the agent loses access on its next call.",
    "settings.automations": "Automations",
    "settings.automationsSub": "the bounded starter catalog \u2014 enable, parameterize, pause",
    "settings.openAutomations": "Open the automations editor",
    "settings.dangerZone": "Danger zone",
    "settings.dangerZoneSub": "non-production only \u2014 irreversible on this installation",
    "settings.resetDataDesc": "Reset this installation to its first-boot state. Domain and workspace config data is wiped; the organization and its users are preserved and stay signed in.",
    "settings.resetDataButton": "Reset data\u2026",
    "settings.resetDataConfirmTitle": "Reset all data?",
    "settings.resetDataConfirmBody": "Type your organization's name to confirm. This cannot be undone.",
    "settings.resetDataConfirmName": "Type this organization name:",
    "settings.resetDataConfirmLabel": "Confirm organization name",
    "settings.resetDataResult": "Cleared {tables} tables, {jobs} job rows, {streams} event streams, {keys} cache keys and {objects} stored files.",
    "settings.resetDataDrainWarning": "A background job was still running when the reset began. It will fail against the wiped data \u2014 harmless, but expect one error in the log.",
    "settings.audit": "Audit log",
    "audit.you": "You",
    "audit.teammate": "A teammate",
    "audit.system": "System",
    "audit.onBehalfOfYou": "on behalf of you",
    "audit.onBehalfOfTeammate": "on behalf of a teammate",
    "settings.auditSub": "every action, attributed \u2014 human, agent, or connector",
    "settings.auditFilters": "Filters",
    "settings.auditEntries": "Entries",
    "settings.auditActor": "Actor",
    "settings.auditEntity": "Entity type",
    "settings.auditEntityId": "Entity id",
    "settings.auditAction": "Action",
    "settings.auditFrom": "From",
    "settings.auditTo": "To",
    "settings.auditExpand": "Show change detail",
    "settings.auditRule": "Authorization rule",
    "settings.auditOnBehalf": "on behalf of",
    "settings.privacy": "Privacy inbox",
    "settings.privacySub": "data-subject requests with their statutory deadlines",
    "settings.due": "due {date}",
    "privacy.addPurpose": "Add purpose",
    "privacy.purposeKey": "Key",
    "privacy.purposeLabel": "Label",
    "privacy.purposeDoi": "Requires double opt-in",
    "privacy.purposeCreate": "Create purpose",
    "privacy.purposeAppendOnly": "A purpose cannot be renamed or removed once created \u2014 the catalogue is append-only. Choose the key carefully.",
    "privacy.facetAll": "All",
    "privacy.overdue": "Overdue",
    "privacy.closed": "Closed \u2014 a closed request never reopens. A new concern is a new request.",
    "privacy.assignee": "Assignee",
    "privacy.assigneeUnassignable": "Once set, an assignee cannot be cleared here.",
    "privacy.resolution": "Resolution",
    "privacy.resolutionRequired": "Closing a request needs its answer.",
    "privacy.movedOn": "This request moved on \u2014 someone else decided it first. Re-read below.",
    "privacy.inProgress": "In progress",
    "privacy.fulfil": "Fulfil",
    "privacy.reject": "Reject",
    "privacy.newRequest": "New request",
    "privacy.kind": "Kind",
    "privacy.person": "Person",
    "privacy.subjectRef": "Subject reference",
    "privacy.dueAt": "Due",
    "privacy.openRequest": "Open request",
    "privacy.erasureNeedsPerson": "An erasure request must name a person in this workspace \u2014 fulfilling it erases that record. A free-text subject cannot be erased.",
    "privacy.accessManual": "An access request is fulfilled by hand: record what you sent in the resolution. This system does not assemble or export the data for you.",
    "privacy.fulfilErasureTitle": "Fulfil erasure request",
    "privacy.erasureIrreversible": "This permanently erases the person across the whole system \u2014 record, captured activity, and derived values. It cannot be undone. The erasure is itself audited.",
    "privacy.typeErase": "Type ERASE to confirm",
    "privacy.erasureConfirm": "Erase + suppress",
    "privacy.legalHold": "Blocked \u2014 legal hold. This person is inside a statutory retention window, so erasure does not win here (Art. 17(3)(b)). The block applies to every role, including admin \u2014 there is no override. The attempt was audited.",
    "settings.pipelines": "Pipelines",
    "settings.pipelinesSub": "Configure pipelines and their stages.",
    "pipeline.new": "New pipeline",
    "pipeline.edit": "Edit pipeline",
    "pipeline.name": "Name",
    "pipeline.default": "Default",
    "pipeline.notDefault": "Not default",
    "pipeline.position": "Position",
    "stage.new": "New stage",
    "stage.edit": "Edit stage",
    "stage.name": "Name",
    "stage.semantic": "Semantic",
    "stage.winProb": "Win probability",
    "stage.semOpen": "Open",
    "stage.semWon": "Won",
    "stage.semLost": "Lost",
    "ob.read": "Read",
    "ob.confirm": "Confirm",
    "ob.url": "Website",
    "ob.urlScheme": "https://",
    "ob.back": "Back",
    "ob.finish": "Into the workspace",
    "ob.restoring": "Restoring your setup\u2026",
    "ob.readKick": "Step 1 of 4 \xB7 company context",
    "ob.readTitle": "Your company",
    "ob.readSub": "Read it from your website, or type it in.",
    "ob.readChoice": "Choose how to describe your company",
    "ob.readWebsite": "Read my website",
    "ob.readWebsiteSub": "I'll research it; you approve every detail.",
    "ob.readManual": "Tell me yourself",
    "ob.readManualSub": "I'll ask one question at a time.",
    "ob.readTrustTitle": "I read public pages only. ",
    "ob.readTrustBody": "I save nothing until you confirm it.",
    "ob.coreIntroTitle": "First, I need to know your legal company.",
    "ob.coreIntroBody": "I need its legal name, address and VAT or register number. Then I learn what you sell and to whom.",
    "ob.coreLegalKicker": "I start with legal identity",
    "ob.corePathLabel": "What I'll learn",
    "ob.corePathLegal": "Legal identity",
    "ob.corePathOffer": "Offer",
    "ob.corePathCustomer": "Customers",
    "ob.coreReadingPage": "I'm reading",
    "ob.coreWebsiteTitle": "Which website should I read?",
    "ob.coreWebsiteBody": "I read the legal notice first, then your products, customers and positioning.",
    "ob.corePreparing": "I'm preparing to read {host}",
    "ob.coreLegalReading": "I'm reading the legal identity on {host}",
    "ob.coreLegalReadingBody": "I look for the legal notice, address and register or VAT number. Unstated details stay empty.",
    "ob.coreBusinessReading": "I'm learning how the business works",
    "ob.coreBusinessReadingBody": "I'm connecting products, customers and positioning to the exact public text that supports them.",
    "ob.coreReady": "I found {count} cited company details",
    "ob.corePartial": "I found {count} useful details, with some gaps",
    "ob.coreReadyBody": "Nothing is saved yet. Review the legal identity first, then the offer and customer.",
    "ob.coreDeferredBody": "I'll resume this read automatically.",
    "ob.coreFailedBody": "I could not read this site well enough, so I stopped instead of guessing. You can tell me yourself.",
    "ob.coreFindingsTitle": "What I found and can support",
    "ob.coreFindingsBody": "Every value carries the public wording behind it. What I cannot verify, I leave empty.",
    "ob.ai.identity": "Hi, I'm Margince",
    "ob.ai.role": "Your company research AI",
    "ob.ai.speaker": "M",
    "ob.ai.speakerName": "Margince",
    "ob.ai.ready": "I'm ready to research",
    "ob.ai.configured": "Configured AI",
    "ob.ai.modelsUsed": "Models used in this task",
    "ob.ai.route": "Task \xB7 tier \xB7 provider",
    "ob.ai.calls": "AI calls",
    "ob.ai.tokens": "Tokens",
    "ob.ai.latency": "Model latency",
    "ob.ai.estimatedCost": "Estimated provider cost",
    "ob.ai.partialEstimate": "Partial \xB7 unpriced usage exists",
    "ob.ai.awaitingModel": "Shown after my first model call",
    "ob.ai.notAvailableYet": "Not available yet",
    "ob.ai.runtimeUnavailable": "Runtime details unavailable",
    // The runtime disclosure is a chip you can open rather than a permanent
    // band: cost is stated WHILE it is being spent, but a reader deciding
    // whether a legal entity is right should not have to read a billing table
    // to get to it.
    "ob.ai.runtimeChip": "What is answering, and what it costs",
    "ob.ai.answeringNow": "What is answering right now",
    "ob.ai.runScope": "This run only. The full log is in Settings \u2192 AI.",
    "ob.ai.tier.localSmall": "local, fast",
    "ob.ai.tier.cheapCloud": "cloud, efficient",
    "ob.ai.tier.premium": "premium reasoning",
    "ob.ai.tier.frontier": "frontier reasoning",
    "ob.ai.tier.localLarge": "local, advanced",
    // The rail footer's plain-language line: the exact ids sit one click away
    // in the runtime chip's "Configured AI" row, so this says only what a
    // non-technical reader needs at a glance — how many models, and where.
    "ob.ai.summary.cloud.one": "1 model, running in the cloud",
    "ob.ai.summary.cloud.other": "{count} models, running in the cloud",
    "ob.ai.summary.local.one": "1 model, running locally",
    "ob.ai.summary.local.other": "{count} models, running locally",
    "ob.ai.summary.hybrid.one": "1 model, split between cloud and local",
    "ob.ai.summary.hybrid.other": "{count} models, split between cloud and local",
    "ob.ai.summary.development.one": "1 model, development mode",
    "ob.ai.summary.development.other": "{count} models, development mode",
    "ob.ai.summary.none": "No model configured yet",
    "ob.ai.summaryProviders.one": "1 provider configured",
    "ob.ai.summaryProviders.other": "{count} providers configured",
    "ob.ai.readFirst": "Start company setup before asking about it.",
    "ob.ai.liveArtifact": "Live, reviewable artifact",
    "ob.ai.companyKnowledge": "What I understand about your company",
    "ob.ai.companyKnowledgeBody": "Website evidence stays separate from our conversation. You decide what becomes company context.",
    "ob.ai.companyKnowledgeManualBody": "Your answers and my suggestions stay editable here. You decide what becomes company context.",
    "ob.ai.askPlaceholder": "Ask me about a finding, correct a detail, or tell me what I missed\u2026",
    "ob.ai.send": "Send to Margince",
    "ob.ai.reviewBoundary": "I can suggest changes here. I only apply them to your draft when you approve.",
    "ob.ai.confirmBoundary": "Nothing becomes company context until you confirm this draft.",
    "ob.ai.confirmCompany": "Confirm and save company",
    "ob.ai.thinking": "I'm checking the dossier and preparing an answer\u2026",
    "ob.ai.suggestedChanges": "Suggested changes to your draft",
    "ob.ai.applyChanges": "Apply to my draft",
    "ob.ai.applied": "Applied to draft",
    "ob.ai.finding": "cited finding",
    "ob.ai.findings": "cited findings",
    "ob.continueManual": "Tell me instead",
    "ob.reviewFindings": "Review what I found",
    "ob.live": "Live",
    "ob.readingHost": "I'm understanding {host}",
    "ob.readStatus.queued": "I'm getting ready",
    "ob.readStatus.deferred": "I'm waiting for AI budget",
    "ob.readStatus.reading": "I'm reading now",
    "ob.readStatus.ready": "I've finished reading",
    "ob.readStatus.partial": "I've finished with some gaps",
    "ob.readStatus.failed": "I need your help",
    "ob.readStatus.confirmed": "I've saved your choices",
    "ob.readStatus.abandoned": "I've stopped",
    "ob.phaseDiscover": "I'm discovering pages",
    "ob.phaseExtract": "I'm extracting cited facts",
    "ob.phaseReady": "I'm preparing your review",
    "ob.pagesRead": "pages I've read",
    "ob.legalEntitiesFound": "legal entities I've found",
    "ob.profileFindings": "profile details I've found",
    "ob.usefulFacts": "other facts I've found",
    "ob.coverageDetails": "What I covered and couldn't read",
    "ob.legalFoundTitle": "Legal entities I found",
    "ob.legalFoundBody": "Each block keeps the registered name, address and register or VAT number. Pick yours in the review.",
    "ob.legalEntity": "Legal entity",
    "ob.confirmWebsite": "I grounded this in {count} public pages. Edit anything; untouched values keep their evidence.",
    "ob.confirmManual": "You told me this directly, so I'll store your answers as human assertions.",
    "ob.legalTitle": "Which legal entity should I use?",
    "ob.legalSub": "I found several entities in the legal notice. Choose yours and I'll fill in its details.",
    "ob.factsTitle": "Other facts I found",
    "ob.factsSelected": "{selected} of {total} selected",
    "ob.factsSub": "Untick anything that should not become company context \u2014 up to 100 facts can be selected.",
    "ob.nowUnderstands": "I now understand",
    "ob.contextReady": "I can use this context for drafts, search, agents and Voice DNA, with sources attached.",
    "ob.s1.kick": "Step 2 of 5 \xB7 confirm",
    "ob.s1.title": "Review what I learned about your company",
    "ob.s1.sub": "I filled only what I could support from your website. Please correct anything that is wrong.",
    "ob.s1.urlPlaceholder": "yourcompany.com",
    "ob.s1.identityLabel": "Legal organization",
    "ob.s1.offerLabel": "Products and offer",
    "ob.s1.customerLabel": "Customer",
    "ob.s1.salesLabel": "Positioning and sales context",
    "ob.s1.fieldRequired": "Required.",
    "ob.s1.requiredMissing": "Fill these in before you continue: {fields}",
    "ob.s1.saving": "Saving\u2026",
    "ob.s1.saveFailed": "Couldn't save your company",
    "ob.s1.savedNote": "Saved to your workspace. Change anything here and continue to save it again.",
    "ob.s1.omitLabel": "I didn't invent anything",
    "ob.s1.omitBody": "I filled only what I could quote from your site. You can add anything I couldn't verify.",
    "ob.readGo": "Read my website",
    "ob.trustPublic": "I only read your public website. No login required.",
    "ob.urlWillRead": "I'll read {host}",
    "ob.readFromSite": "read from site",
    "ob.failTitle": "I couldn't read enough from this website",
    "ob.tryAnother": "Try another URL",
    "ob.manualChapterLegal": "Your legal organization",
    "ob.manualChapterOffer": "Products and offer",
    "ob.manualChapterCustomer": "Ideal customer",
    "ob.manualChapterSales": "How you sell",
    "ob.manualNext": "Next question",
    "ob.manualLater": "Add later",
    "ob.manualReview": "Review my answers",
    "ob.manualRequired": "Required to create a usable company profile",
    "ob.manualOptional": "Optional \u2014 leave it empty to add later",
    "ob.manual.display_name": "What name do customers know your company by?",
    "ob.manual.display_nameHint": "Use the familiar company or trading name shown throughout Margince.",
    "ob.manual.legal_name": "What is the full registered legal name?",
    "ob.manual.legal_nameHint": "Include the legal form, such as GmbH, Ltd, Inc. or AG. Add it later if it does not apply.",
    "ob.manual.registered_address": "What is the registered address?",
    "ob.manual.registered_addressHint": "Use the official address from the commercial register or legal notice.",
    "ob.manual.register_vat": "What are the register and VAT/UID numbers?",
    "ob.manual.register_vatHint": "Enter the identifiers exactly as issued. Leave this empty when none applies.",
    "ob.manual.industry": "Which industry is the company in?",
    "ob.manual.industryHint": "Choose the description your customers would immediately recognize.",
    "ob.manual.history": "Is there useful company history Margince should know?",
    "ob.manual.historyHint": "For example founding year, origin or an important change in the business.",
    "ob.manual.offer_summary": "What products or services do you sell?",
    "ob.manual.offer_summaryHint": "One or two concrete sentences are enough. This is the commercial explanation Margince will use.",
    "ob.manual.value_proposition": "What outcome does the offer create?",
    "ob.manual.value_propositionHint": "Explain the value customers receive, not only the product features.",
    "ob.manual.usp": "What makes customers choose you?",
    "ob.manual.uspHint": "Name the strongest meaningful difference from the alternatives.",
    "ob.manual.icp": "Who is your ideal customer?",
    "ob.manual.icpHint": "Describe the companies or people that benefit most \u2014 size, industry, situation or geography.",
    "ob.manual.buying_center": "Who evaluates, buys or approves the purchase?",
    "ob.manual.buying_centerHint": "List the typical roles and who has the final say.",
    "ob.manual.customer_pains": "What problems bring those customers to you?",
    "ob.manual.customer_painsHint": "Use the problems customers would describe in their own words.",
    "ob.manual.desired_outcomes": "What are they trying to achieve?",
    "ob.manual.desired_outcomesHint": "Describe the practical or business outcomes they care about.",
    "ob.manual.buying_intents": "What usually signals buying interest?",
    "ob.manual.buying_intentsHint": "For example a new initiative, hiring pattern, deadline or operational problem.",
    "ob.manual.common_objections": "What objections do you hear most often?",
    "ob.manual.common_objectionsHint": "Include the concerns that regularly slow down or stop a purchase.",
    "ob.manual.sales_motion": "How does a typical sale happen?",
    "ob.manual.sales_motionHint": "Describe the path from first conversation to decision, including trials or procurement if relevant.",
    "ob.field.display_name": "Company name",
    "ob.field.offer_summary": "What do you sell?",
    "ob.field.icp": "Ideal customer",
    "ob.field.buying_center": "Who buys",
    "ob.field.value_proposition": "Value proposition",
    "ob.field.usp": "What sets you apart",
    "ob.field.customer_pains": "Customer pains",
    "ob.field.desired_outcomes": "Desired outcomes",
    "ob.field.buying_intents": "Buying intents",
    "ob.field.common_objections": "Common objections",
    "ob.field.sales_motion": "Sales motion",
    "ob.field.legal_name": "Registered legal name",
    "ob.field.registered_address": "Registered address",
    "ob.field.register_vat": "Register / VAT ID",
    "ob.field.industry": "Industry",
    "ob.field.history": "Company history",
    "ob.s3.title": "Look what you've built \u2014",
    "ob.s3.titleEm": "with nothing connected.",
    "ob.s3.sub": "Your workspace knows your business and your voice. Connect your inbox and it fills itself.",
    "ob.s3.subNoVoice": "Your workspace knows your business. Connect your inbox and it fills itself.",
    "ob.s3.cardProfile": "Business profile",
    "ob.s3.cardProfileBody": "Confirmed and saved to your company page. Fields read from your site keep their source.",
    "ob.s3.cardProfileSkippedBody": "Read from your site but not saved \u2014 you skipped the confirm step. Go back to confirm it.",
    "ob.s3.cardVoice": "Your writing voice",
    "ob.s3.cardVoiceBody": "Built from the corpus you just gave us. Drafts will sound like you from day one.",
    "ob.s3.cardVoiceSkippedBody": "You skipped this step, so drafts use a neutral starter voice. Build yours anytime in Settings.",
    "ob.s3.cardPipeline": "Sales pipeline",
    "ob.s3.cardPipelineBody": "The standard 7-stage B2B template, tuned to your industry. Empty until you connect your inbox.",
    "ob.s3.cardDraft": "A sample draft, in your voice",
    "ob.s3.cardDraftExample": "A sample draft",
    "ob.s3.cardDraftBody": "See it below.",
    "ob.s3.exampleTag": "Illustrative example \u2014 not written from your data yet",
    "ob.s3.exampleProspect": "Nordwind Robotics",
    "ob.s3.draftSample": "Subject: Quick question on your assembly line\n\nHi {{name}} \u2014 saw {company} runs discrete assembly at scale. We help teams like yours get a working robotic cell running in 6 weeks without ripping out your existing PLCs. Worth a 15-minute look? Best, Lars",
    "ob.s3.originLabel": "Where this pipeline comes from",
    "ob.s3.originBody": "The standard B2B stage template, tuned to your industry from the read. Empty until you connect. You approve what becomes a deal.",
    "ob.s3.stillNothing": "Still nothing connected. You're in control of when that changes.",
    "ob.s4.sub": "You've built the brain. Connect your inbox and your CRM fills itself \u2014 people, companies, and deals captured automatically, so you never type them.",
    "ob.s4.provGoogle": "Google",
    "ob.s4.provMicrosoft": "Microsoft",
    "ob.s4.provImap": "Any inbox (IMAP)",
    "ob.s4.microsoftBtn": "Allow access to my Microsoft",
    "ob.s4.microsoftHint": "Read-only mail access. You can disconnect any time from Settings.",
    "ob.s4.microsoftUnverified": `You may see an "unverified app" notice \u2014 that's this self-hosted install, not a third party.`,
    "ob.s4.microsoftFailed": "The Microsoft connection didn't complete.",
    "ob.s4.connectOkTitle": "You're connected",
    "ob.s4.connectOkBody": "Your mailbox is linked. Capture begins on the next sync.",
    "ob.s4.connectVerifying": "Confirming the connection\u2026",
    "ob.s4.connectLive": "Live and capturing",
    "ob.s4.connectConfirmFailed": "We couldn't confirm the connection.",
    "ob.s4.connectRetry": "Head to Settings \u2192 Integrations to try connecting again.",
    "ob.s4.connectDenied": "You declined access \u2014 nothing was connected.",
    "ob.s4.googleBtn": "Allow access to my Gmail",
    "ob.s4.soon": "Soon",
    "ob.s4.googleHint": "Reads your mail, and sends only what you approve. You grant it on Google's own screen, and can disconnect any time.",
    "ob.s4.googleUnverified": "If Google warns about an \u201Cunverified app\u201D, choose Advanced \u2192 Continue. Nothing sends without your approval.",
    "ob.s4.googleOkTitle": "Gmail connected",
    "ob.s4.googleOkBody": "Capture is running in the background \u2014 new mail lands on your timeline within about a minute, and it keeps itself in sync from here on.",
    "ob.s4.googleLive": "Connection verified \u2014 background capture is on",
    "dedupe.title": "Possible duplicates",
    "dedupe.intro": "Pairs the capture pipeline flagged as likely the same person or company. Merging keeps both records' history; dismissing tells the system to never ask about this pair again.",
    "dedupe.loading": "Loading the review queue\u2026",
    "dedupe.empty": "No duplicates waiting \u2014 the queue is clear.",
    "dedupe.confidence": "Match confidence:",
    "dedupe.field": "Field",
    "dedupe.left": "Keep left",
    "dedupe.right": "Keep right",
    "dedupe.kindPerson": "Person",
    "dedupe.kindOrganization": "Company",
    "dedupe.mergeCta": "Merge into selected",
    "dedupe.notDuplicateCta": "Not a duplicate",
    "dedupe.decided": "Decision saved.",
    "dedupe.undoCta": "Undo",
    "dedupe.undone": "Pair re-opened.",
    "dedupe.dismissNote": "Dismiss",
    "backfill.title": "Import your mail history",
    "backfill.intro": "Choose how far back to import. You'll see the scope and estimated cost before anything runs \u2014 and you can skip this entirely.",
    "backfill.windowLabel": "Import window",
    "backfill.window3m": "3 months",
    "backfill.window6m": "6 months",
    "backfill.window12m": "12 months",
    "backfill.previewCta": "Show me the scope first",
    "backfill.previewLoading": "Counting your mailbox\u2026",
    "backfill.estimateMessages": "Messages in this window:",
    "backfill.estimateCost": "Estimated AI cost:",
    "backfill.estimateNote": "An estimate, not a bill \u2014 actual usage is metered and visible as it happens.",
    "backfill.startCta": "Start the import",
    "backfill.starting": "Starting\u2026",
    "backfill.skip": "Skip the history import",
    "backfill.skippedNote": "No history imported. New mail is still captured from now on \u2014 you can start an import later from Settings.",
    "backfill.loading": "Checking import status\u2026",
    "backfill.statusUnavailable": "The import status can't be read right now \u2014 capture itself keeps running.",
    "backfill.queuedTitle": "Import queued",
    "backfill.runningTitle": "Importing your mail history",
    "backfill.doneTitle": "History import complete",
    "backfill.errorTitle": "The import hit a problem",
    "backfill.cancelledTitle": "Import cancelled",
    "backfill.progressLabel": "Import progress",
    "backfill.countScanned": "Messages scanned",
    "backfill.countCaptured": "Captured",
    "backfill.statEmails": "Emails captured",
    "backfill.statPeople": "People",
    // The count is domains this run raised a company question for, not
    // companies created — a domain becomes one only if its site says so.
    "backfill.statCompanies": "Companies to check",
    "backfill.errorNote": "It will retry on its own; everything captured so far is kept.",
    "backfill.cancel": "Stop the import",
    "backfill.cancelledNote": "Stopped. Everything captured so far is kept.",
    "backfill.unsupportedNote": "This mailbox type can't be backfilled \u2014 only new mail is captured from now on.",
    "backfill.narrowingNote": "A wider window already ran for this mailbox; the import window can only be widened, not narrowed.",
    "backfill.staleUpdated": "Last updated {duration} ago \u2014 no recent progress.",
    // Connected inboxes (Settings → Integrations): the "manage in Settings"
    // surface the onboarding copy promises.
    "connectors.title": "Connected inboxes",
    "connectors.sub": "Mailboxes capturing into your CRM. Disconnect any one when you need to \u2014 already-captured records stay.",
    "connectors.loading": "Loading your connections\u2026",
    "connectors.loadFailed": "Couldn't load your connections.",
    "connectors.empty": "No inbox is connected yet.",
    "connectors.connectCta": "Connect an inbox",
    "connectors.provGmail": "Gmail",
    "connectors.provGcal": "Google Calendar",
    "connectors.provGraph": "Microsoft",
    "connectors.provImap": "IMAP mailbox",
    "connectors.statusConnected": "Capturing",
    "connectors.statusPending": "Pending \u2014 not yet confirmed live",
    "connectors.statusReauth": "Needs reconnect",
    "connectors.statusError": "Sync error",
    "connectors.statusDisconnected": "Disconnected",
    "connectors.cannotSend": "Capturing only \u2014 cannot send",
    "connectors.reconnectToSend": "Reconnect this mailbox to send from it. A mailbox connected before sending existed cannot be upgraded in place \u2014 the provider only grants sending on a fresh connection.",
    "connectors.lastSynced": "Last synced {at}",
    "connectors.neverSynced": "Waiting for the first sync",
    "connectors.nextCheck": "Next check ~{at}",
    "connectors.polled": "Polled on a schedule (no push subscription)",
    "connectors.pushRenewal": "Push renewal by {at}",
    "connectors.notConfigured": "Mail capture isn't configured in this deployment.",
    "connectors.reconnect": "Reconnect",
    "connectors.disconnect": "Disconnect",
    "connectors.disconnectTitle": "Disconnect this inbox?",
    "connectors.disconnectBody": "This will delete the credential we stored for this mailbox. Capture stops immediately; everything already captured stays in your CRM, and reconnecting will ask for permission again.",
    "connectors.disconnectBodyGoogleNote": "Google may still list Margince under your account's third-party access \u2014 remove it there if you want to revoke it fully.",
    "connectors.disconnectBodyMicrosoftNote": "Microsoft may still list Margince among your account's connected apps \u2014 remove it there if you want to revoke it fully.",
    "connectors.errRateLimited": "The provider is throttling us. Capture is running slower than usual; nothing is lost.",
    "connectors.errUnreachable": "We couldn't reach the provider. We'll keep retrying.",
    "connectors.errAuth": "The provider rejected our credentials. Reconnect to resume.",
    "connectors.errHistoryGone": "The provider's change history expired. The next sync re-anchors from a fresh point.",
    "connectors.errInternal": "Something went wrong on our side. We stopped rather than capture partial data.",
    "connectors.errUnknown": "Capture hit a problem we can't classify yet. We'll keep retrying.",
    // The OAuth return outcome (Task 2): the callback lands back on
    // #/settings/integrations/{outcome} — a dismissible inline note driven by
    // that route segment, never a claim the server hasn't confirmed.
    "connectors.oauthOk": "Connected. Your mailbox is now capturing.",
    "connectors.oauthDenied": "You declined access \u2014 nothing was connected.",
    "connectors.oauthError": "The connection couldn't be completed \u2014 please try again.",
    // Two failures that "try again" would be wrong about: the provider refused
    // the grant (retrying the same way repeats it), and the provider's API isn't
    // enabled for this deployment (no user action can clear it).
    "connectors.oauthRejected": "The provider declined the connection. Make sure you accept every permission it asks for, then try connecting again.",
    "connectors.oauthMisconfigured": "This deployment can't complete that connection yet \u2014 the provider's API isn't enabled for it. An administrator needs to enable it; the server log names which API.",
    "connectors.dismissOutcome": "Dismiss",
    // The always-present "Add a connection" affordance (Task 1): the empty
    // state and the roster footer share the same not-yet-connected provider
    // buttons, so the copy that names them lives once here.
    "connectors.addConnection": "Add a connection",
    "connectors.googleSeparateNote": "Gmail and Google Calendar connect separately.",
    "connectors.providerNotConfigured": "{provider} isn't configured in this deployment.",
    // The inline IMAP connect form (Task 6): first-connect and reconnect for
    // the one credential provider, done in Settings instead of bouncing to
    // onboarding.
    "connectors.imapConnectCta": "Connect an IMAP mailbox",
    "connectors.imapModalTitle": "Connect an IMAP mailbox",
    "connectors.imapHost": "IMAP server",
    "connectors.imapPort": "Port",
    "connectors.imapUsername": "Email address",
    "connectors.imapSecret": "App password",
    "connectors.imapMailbox": "Mailbox",
    "connectors.imapMaxMessages": "Messages per sync",
    "connectors.imapSecretHint": "Use an app-specific password. We seal it in the credential vault and read your mail on a schedule until you disconnect \u2014 disconnecting deletes it.",
    "connectors.imapSubmitCta": "Connect",
    "connectors.imapLoginRejected": "The mailbox rejected these credentials. Check host, email and app password.",
    "connectors.imapUnreachable": "The mail server could not be reached.",
    // The Telegram connector panel (Task 17, design §9.1-§9.2): one bot
    // connects for the whole workspace — no OAuth handshake, a BotFather
    // token submitted through the same inline-form shape the IMAP connector
    // uses. Unlike the mail providers, the connection stays editable in
    // place: replacing the token goes through PATCH, never a disconnect.
    "connectors.provTelegram": "Telegram",
    "connectors.telegramTitle": "Telegram bot",
    "connectors.telegramSub": "One bot receives and sends messages for the whole workspace.",
    "connectors.telegramNotConfigured": "Messaging channels aren't configured in this deployment.",
    "connectors.telegramConnectCta": "Connect a Telegram bot",
    "connectors.telegramEditToken": "Replace token",
    "connectors.telegramDisconnectTitle": "Disconnect this bot?",
    "connectors.telegramDisconnectBody": "This deletes the stored token and stops checking the bot for new messages. Capture and sending stop immediately; everything already captured stays in your CRM.",
    "connectors.telegramModalTitle": "Connect a Telegram bot",
    "connectors.telegramEditTitle": "Replace the bot token",
    "connectors.telegramBotToken": "Bot token",
    "connectors.telegramBotTokenHint": "Paste the token BotFather gave you when you created the bot. We seal it in the credential vault and never show it again.",
    "connectors.telegramSubmitCta": "Connect",
    "connectors.telegramReplaceCta": "Replace token",
    "connectors.telegramConnectedAs": "Connected as @{username}.",
    // The workspace's own consumer-mail list (CAP-PARAM-5): what the shipped
    // baseline missed, and what it got wrong. Admin-curated and shared, because
    // whether a domain can name a company is a fact about the domain.
    "consumerMail.title": "Consumer mail domains",
    "consumerMail.sub": "Mail from a consumer mailbox still creates the person \u2014 it just never creates a company. Margince ships a list of these providers; add what it missed, or take back a domain it wrongly claimed.",
    "consumerMail.domainLabel": "Domain",
    "consumerMail.domainPlaceholder": "provider.example",
    "consumerMail.kindLabel": "What this domain is",
    "consumerMail.kind.extra": "Consumer mail \u2014 never a company",
    "consumerMail.kind.never": "A real company \u2014 ignore the shipped list",
    "consumerMail.add": "Add",
    "consumerMail.remove": "Remove",
    "consumerMail.none": "Nothing added. The shipped list decides every domain.",
    "consumerMail.adminOnly": "You do not have permission to change this list.",
    "consumerMail.addOnly": "You can add consumer-mail domains. Overriding the shipped list and removing entries need an admin.",
    "consumerMail.baselineTitle": "Shipped list",
    "consumerMail.baselineCount": "Margince ships with {total} known consumer-mail domains.",
    "consumerMail.baselineSearchLabel": "Search the shipped list",
    "consumerMail.baselinePlaceholder": "gmail.com",
    "consumerMail.baselineNone": "No shipped domain matches.",
    "consumerMail.baselineMore": "Showing the first {shown} of {matched} matches.",
    "ob.s4.googleVerifying": "Verifying the connection\u2026",
    "ob.s4.googleDenied": "You declined the Google consent",
    "ob.s4.googleFailed": "The Google connection didn't complete",
    "ob.s4.googleRetry": "Nothing was stored. You can try again whenever you like \u2014 or connect over IMAP instead.",
    "ob.s4.imapHost": "IMAP host",
    "ob.s4.imapHostPlaceholder": "imap.gmail.com",
    "ob.s4.imapPort": "Port",
    "ob.s4.imapEmail": "Email",
    "ob.s4.imapPassword": "App password",
    "ob.s4.imapMailbox": "Mailbox",
    "ob.s4.imapMax": "How many recent emails",
    "ob.s4.imapHint": "Use an app password. We store it encrypted, and disconnecting deletes it.",
    "ob.s4.imapConnect": "Test and connect",
    "ob.s4.connecting": "Connecting securely\u2026",
    "ob.s4.accessToggle": "What access this gives",
    "ob.s4.scope1Lead": "We read \u2014 we don't clutter.",
    "ob.s4.scope1Rest": "Your mail becomes contacts, companies and activities, captured automatically.",
    "ob.s4.scope2Lead": "We never send anything without your approval.",
    "ob.s4.scope2Rest": "Drafts wait in your approval inbox.",
    "ob.s4.scope3Lead": "Your data stays in your workspace.",
    "ob.s4.scope3Rest": "Own-your-data \u2014 export or delete everything anytime.",
    "ob.s4.scope4Lead": "Disconnect in one click.",
    "ob.s4.scope4Rest": "The CRM keeps working; it just stops capturing.",
    "ob.s4.capturedTitle": "Mailbox connected",
    "ob.s4.capturedBody": "Your CRM is building itself. New mail lands here as the first sweep runs, usually in minutes.",
    "ob.s4.enterCrm": "Enter your CRM",
    "ob.s4.connectFailed": "Couldn't connect that mailbox",
    "ob.s4.notNow": "Not now",
    "ob.conv.threadLabel": "Onboarding conversation",
    "ob.conv.welcome": "Hi, I am Margince. I set up your CRM from what already exists, and I show a source for everything.",
    "ob.conv.welcomeMember": "Hi, I am Margince. Your team is already set up. Two short steps and you are in.",
    "ob.conv.read.started": "Reading {host} now. I will tell you what I find.",
    "ob.conv.read.pages": "Pages read so far: {pages}.",
    "ob.conv.read.learnedField": "Learned {field}: {value}",
    "ob.conv.read.extracting": "Done crawling. Now extracting what the site says about your business.",
    "ob.conv.read.warning": "Heads up: {warning}",
    "ob.conv.read.failed": "I could not read that site. Try another URL, or tell me directly.",
    "ob.conv.read.deferred": "The read is paused for now. I will pick it up again automatically.",
    "ob.conv.read.pollFailed": "I lost the connection while reading. What I already found is kept.",
    "ob.conv.clarify.intro": "One thing I need you to decide. The site is ambiguous here.",
    "ob.conv.clarify.entity": "The site names more than one legal entity. Which one is this installation for?",
    "ob.conv.review.ready": "I prepared the mapping. Review it and confirm what is right.",
    "ob.conv.company.confirmed": "Company profile confirmed. Everything I stored carries its source.",
    "ob.conv.manual.chosen": "I will type it in myself.",
    "ob.conv.voice.skipped": "Skip voice for now.",
    "ob.conv.voice.uploadAdded": "Added {name}.",
    "ob.conv.voice.speakerQuestion": "This transcript has several speakers. Which one is you? Only your own words count.",
    "ob.conv.voice.speakerOptionDetail": "words: {words} \xB7 turns: {turns}",
    "ob.conv.voice.guideSpeaker": "A speaker choice is waiting on the right \u2014 pick which one is you.",
    "ob.conv.voice.speakerFoot": "Your choice applies to this file only.",
    "ob.conv.voice.speakerContinue": "Use this speaker",
    "ob.conv.voice.continueSkippedStatus": "Skipped for now \u2014 add it later in Settings.",
    "ob.conv.voice.continueFailedStatus": "Your material is safe \u2014 retry now, or continue and pick this up later.",
    "ob.conv.voice.continueDeferredStatus": "No action needed here \u2014 continue, and it finishes on its own.",
    "ob.conv.voice.collectAsk": "Send me things you wrote. Call transcripts work best; plain documents work too.",
    "ob.conv.voice.composer": "Paste the text you wrote here",
    "ob.conv.voice.dropHint": "You can also drop files anywhere in this conversation.",
    "ob.conv.voice.fileSkipped": "I cannot read {name}. I take .txt, .md, .vtt, .srt, or .json.",
    "ob.conv.voice.fileEmpty": "There are no words in {name}, so nothing was counted.",
    "ob.conv.voice.reactionTranscript": "Words kept: {kept} of {total}. Only your turns count; speech sharpens your voice most.",
    "ob.conv.voice.reactionDocument": "Words counted: {words}. Every word here is yours, so all of them count.",
    "ob.conv.voice.refusalUnattributed": "That looks like a conversation, but I cannot tell which words are yours, so I counted none.",
    "ob.conv.voice.refusalSpeaker": "I could not find that speaker in the transcript. Nothing was counted.",
    "ob.conv.voice.refusalUnsupported": "I could not parse that file as text or a transcript. Nothing was counted.",
    "ob.conv.voice.ingestFailed": "I could not add that source: {detail}",
    "ob.conv.voice.ingestUnexpected": "I could not add that source. Try again in a moment.",
    "ob.conv.voice.pasteAdd": "Yes, add it to my corpus.",
    "ob.conv.voice.pasteDiscard": "No, discard it.",
    "ob.conv.voice.pasteSource": "Pasted text",
    "ob.conv.voice.buildFloor": "Own words so far: {words}. I need at least {min} before I can build.",
    "ob.conv.voice.buildNudge": "I have enough to build. More helps: 4,000 words or more sharpen your voice noticeably.",
    "ob.conv.voice.buildChip": "Build my voice profile",
    "ob.conv.voice.retryBuild": "Try the build again",
    "ob.conv.voice.buildPollFailed": "I lost the connection during the build. Your texts are kept; try the build again.",
    "ob.conv.voice.statusBuilding": "Building your voice profile",
    "ob.conv.voice.resultTitle": "Here is your voice, in your own words.",
    "ob.conv.voice.resultLoading": "Loading what the build learned.",
    "ob.conv.voice.resultEmpty": "The build finished, but there is nothing to show yet. You can review it in Settings.",
    "ob.conv.voice.candidateNote": "This version needs your review before it goes live. You can approve it in Settings.",
    "ob.conv.voice.artifactTitle": "Voice corpus",
    "ob.conv.voice.artifactBody": "Only your own words count here. Every number comes from the server after speaker filtering.",
    "ob.conv.voice.artifactEmpty": "Nothing collected yet. Attach a transcript or a text you wrote.",
    "ob.conv.voice.meterWords": "Own words: {words} of {target}",
    "ob.conv.voice.meterBand": "Quality: {band}",
    "ob.conv.voice.manifestKept": "Kept {kept} of {total} words",
    "ob.conv.voice.manifestWords": "{words} words",
    "ob.conv.voice.registerMix": "Registers: {mix}",
    "ob.conv.voice.stageTitle": "Build progress",
    "ob.conv.corpus.words": "Own words in your corpus now: {words}.",
    "ob.conv.corpus.band": "Corpus quality moved to {band}.",
    "ob.conv.build.snapshot": "Locking in your corpus.",
    "ob.conv.build.extract": "Finding your signature moves.",
    "ob.conv.build.evaluate": "Testing drafts against held-out samples.",
    "ob.conv.build.activate": "Activating your voice profile.",
    "ob.conv.build.succeeded": "Your voice profile is ready.",
    "ob.conv.build.deferred": "The build is queued behind budget. It will run automatically.",
    "ob.conv.build.failed": "The build did not finish. Your texts are kept and you can retry anytime.",
    "ob.conv.recap": "Here is what your CRM knows now, with a source for every item.",
    "ob.conv.consent": "Last step: what may I capture, and for which purpose? Nothing is on by default.",
    "ob.conv.done": "Setup complete. Your CRM is ready.",
    "ob.conv.composer": "Ask me, or paste your website",
    "ob.conv.clarify.question": "{question}",
    "ob.conv.clarify.optionDetail": "{detail}",
    "ob.conv.clarify.dismiss": "Skip this - I will set it myself",
    "ob.conv.clarify.keepMine": "Keep my value",
    "ob.conv.review.skipped": "You skipped: {fields}. Edit them any time.",
    "ob.conv.clarify.applyFailed": "I could not record that choice: {detail} Pick it again.",
    "ob.conv.clarify.applyMissing": "The server did not confirm that choice. Pick it again.",
    "ob.conv.loadFailed": "I could not check your setup. Please try again.",
    "ob.conv.retry": "Try again",
    "ob.conv.connect.persistFailed": "I could not record the finish. Try again.",
    "ob.conv.review.title": "Here is everything I found. Correct me.",
    "ob.conv.review.showMore": "Show full text",
    "ob.conv.review.showLess": "Show less",
    "ob.conv.review.continue": "Continue",
    "ob.conv.review.progressLabel": "Required fields completed",
    "ob.conv.review.requiredRemaining.one": "{count} field needed before you can continue",
    "ob.conv.review.requiredRemaining.other": "{count} fields needed before you can continue",
    "ob.conv.review.requiredDone": "Nothing more needed \u2014 you can continue.",
    "ob.conv.review.confirmQuestionOpen": "A decision is still open. Answer it to continue.",
    "ob.conv.triage.stateRequired": "required, still empty",
    "ob.conv.triage.stateEmpty": "empty",
    "ob.conv.triage.stateTyped": "typed by you",
    "ob.conv.triage.stateStored": "from your profile",
    // A value the entity census read off the legal notice — the one company the
    // site names, or the candidate the human picked from several. Nothing ever
    // scored it, so the word names WHERE it came from; "chosen by you" would be
    // false on the sole-candidate path, where nobody was asked anything.
    "ob.conv.triage.stateQuoted": "read from your legal notice",
    // Where a value would stand on an empty row. It says only that the row is
    // empty: the same line serves the manual path, where nothing ever read the
    // site, and a read-backed board, where the wire says nothing about why any
    // one field came back missing. Naming a cause here would invent one.
    "ob.conv.triage.emptyHint": "Nothing here yet. Yours to add.",
    "ob.conv.triage.legalNotPublished": "Not stated on your legal or imprint page. Yours to add.",
    "ob.conv.triage.legalNotChecked": "I did not find a legal or imprint page on your site to check. Yours to add.",
    // Several companies stand on the one imprint. The value IS on the page, so
    // saying it is not stated would be false; what is missing is the human's
    // decision about which company this installation belongs to.
    "ob.conv.triage.legalUnpicked": "Your imprint names more than one company. Choose which one is yours and I will fill this in.",
    // The omission notice on an empty row, once a read has actually run: the
    // field is named as withheld rather than left blank, and the reason is only
    // ever one the read can support for THAT field. The read's crawl-wide
    // warnings belong to the coverage card, which states each under its own
    // heading; beside a field they would name a cause the read never gave.
    "ob.conv.triage.omittedLabel": "Omitted, not guessed",
    "ob.conv.triage.omittedField": "{field}: {reason}",
    "ob.conv.triage.mapLabel": "Jump to a section",
    "ob.conv.triage.sectionBlocking": "{count} needed to continue",
    "ob.conv.triage.sectionAdvisory": "{count} worth a check",
    "ob.conv.triage.blockingHead": "Needed to continue",
    "ob.conv.triage.advisoryHead": "Worth a check",
    "ob.conv.triage.sectionSettled": "Nothing outstanding here",
    "ob.conv.triage.sectionMore": "+{count} more",
    "ob.conv.triage.restTitle": "Background, not work",
    "ob.conv.triage.looksSolid": "Looks solid \xB7 {count}",
    "ob.conv.triage.companyWebsite": "Website",
    "ob.conv.triage.sourceCount": "{count} src",
    "ob.conv.triage.peopleLabel": "People",
    "ob.conv.triage.peopleCount": "{count} found",
    "ob.conv.triage.peopleEmpty": "No people found on your site.",
    "ob.conv.triage.factsLabel": "Facts",
    "ob.conv.triage.factsCount": "{count} found",
    "ob.rail.spend": "Tokens this setup",
    "ob.rail.tokensUnit": "tok",
    "ob.conv.scene.step": "Step {n} of {m} \xB7 {label}",
    "ob.conv.scene.detour": "A quick detour",
    "ob.conv.scene.decisionSub": "Your site names several legal entities. The one you pick goes on every quote and invoice.",
    "ob.conv.scene.continue": "Continue",
    "ob.conv.scene.candidates": "{count} candidates",
    "ob.conv.connect.sceneTitle": "Connect your accounts.",
    "ob.conv.connect.sceneSub": "I build your contacts, companies and history from what is already in your inbox.",
    "ob.conv.connect.mailboxTitle": "Your mailbox",
    "ob.conv.connect.mailboxHint": "Pick one. This is where your contacts, companies and history come from.",
    "ob.conv.connect.networkTitle": "Your network",
    "ob.conv.connect.networkHint": "Optional but worth it. Turns who you know into accounts and watches them for triggers.",
    "ob.conv.connect.required": "required",
    "ob.conv.connect.recommended": "recommended",
    "ob.conv.connect.gmailBrings": "Mail, contacts and calendar from Google",
    "ob.conv.connect.microsoftBrings": "Mail, contacts and calendar over the Graph API",
    "ob.conv.connect.imapBrings": "Any other mail host, with an app password",
    "ob.conv.connect.linkedinAuth": "Profile link, read only",
    "ob.conv.connect.scopeGoogle": "OAuth, read and send scopes",
    "ob.conv.connect.scopeMicrosoft": "OAuth, Graph API",
    "ob.conv.connect.scopeImap": "Any other provider, app password",
    "ob.conv.connect.connectCta": "connect \u2192",
    "ob.conv.connect.connectedCta": "connected",
    "ob.conv.connect.blockedCard": "You already picked a mailbox. Disconnect it in Settings to switch.",
    "ob.conv.connect.guaranteesToggle": "What connecting actually does",
    "ob.conv.connect.railPromise": "We only read, and nothing sends without your approval.",
    "ob.conv.connect.dialogHeadlineAccess": "{name} access needed",
    "ob.conv.connect.dialogHeadlineImap": "Connect your mail host",
    "ob.conv.connect.dialogIntro": "{brings}. I read it once to build your contacts and history, then keep it in sync.",
    "ob.conv.connect.dialogClose": "Close",
    "ob.conv.connect.linkedinName": "LinkedIn",
    "ob.conv.connect.linkedinConnected": "Connected",
    "ob.conv.connect.linkedinSkippedNote": "Skipped: add it later in Settings",
    "ob.conv.connect.rosterFailedTitle": "Could not check your mailboxes",
    "ob.conv.connect.rosterFailedBody": "Something went wrong loading your connection status. Try again before picking a provider.",
    "ob.conv.voice.sceneTitle": "Teach me how you write.",
    "ob.conv.voice.sceneSub": "This CRM drafts every email in your own words, and nothing sends until you approve it.",
    "ob.conv.voice.heroBody": "It learns your tone, rhythm and phrasing from your own writing, and from nobody else's.",
    "ob.conv.voice.whyToggle": "Why this matters",
    "ob.conv.voice.dropTitle": "Drop your writing here",
    "ob.conv.voice.dropSub": "Sent mail works best, because it shows how you write when you want something.",
    "ob.conv.voice.browse": "Browse files",
    "ob.conv.voice.pasteInstead": "Paste text instead",
    "ob.conv.voice.sourcesTitle": "Sources",
    "ob.conv.voice.meterLabel": "Progress toward the {min}-word minimum",
    "ob.conv.voice.meterProgress": "{words} of {min} words",
    "ob.conv.voice.meterReady": "{words} words \u2014 enough to build. More still sharpens it.",
    "ob.conv.voice.footReady": "Training takes about a minute. You will see a sample before anything is saved.",
    "ob.conv.voice.footFloor": "{min} words minimum. Below that the model just copies phrasing.",
    "ob.conv.voice.buildingTitle": "Learning your voice",
    "ob.conv.voice.buildingMeta": "{words} words, {sources} sources",
    "ob.conv.voice.resultSub": "Read the sample first. If it lands, confirm. If it is off, add more sources and I rebuild.",
    "ob.conv.voice.resultSubNoSample": "Your corpus is too small for a sample draft. Here is what the build learned. Add more sources.",
    "ob.conv.voice.resultContinue": "That is my voice",
    "ob.conv.voice.sampleEyebrow": "Sample, not sent",
    "ob.conv.voice.sampleAnother": "Another scenario",
    "ob.conv.voice.sampleSubjectLabel": "Subject",
    "ob.conv.voice.sampleWhyTag": "Why",
    "ob.conv.voice.dimensionsTitle": "Measured dimensions",
    "ob.conv.voice.dimensionsCount": "Measured: {count}",
    "ob.conv.voice.dimSentenceName": "Sentence length",
    "ob.conv.voice.dimSentencePoleLow": "Terse",
    "ob.conv.voice.dimSentencePoleHigh": "Elaborate",
    "ob.conv.voice.dimSentenceMeasured": "Measured",
    "ob.conv.voice.dimSentenceEvidence": "{count} words per sentence on average.",
    "ob.conv.scene.evidence": "evidence",
    "ob.conv.scene.hideEvidence": "hide evidence",
    "ob.conv.scene.whyThis": "What I read",
    "ob.conv.scene.foundOn": "Found on",
    "ob.conv.guide.decision": "I need one decision from you: {question} It is on the right, with the evidence for each option.",
    "ob.conv.guide.reviewBlocked.one": "Your review is ready on the right. {count} field blocks confirm.",
    "ob.conv.guide.reviewBlocked.other": "Your review is ready on the right. {count} fields block confirm.",
    "ob.conv.guide.reviewAdvisory.one": "Your review is ready on the right. Nothing blocks you; {count} thing is worth a look.",
    "ob.conv.guide.reviewAdvisory.other": "Your review is ready on the right. Nothing blocks you; {count} things are worth a look.",
    "ob.conv.guide.reviewClean": "Your review is ready on the right. It looks clean, check what you want and confirm when ready.",
    "ob.conv.guide.attentionHeading": "These need your input",
    "ob.conv.guide.attentionGroup.blocking": "Needed before you can continue",
    "ob.conv.guide.attentionGroup.decisions": "Needs a decision",
    "ob.conv.guide.attentionGroup.advisory": "Worth a look",
    "ob.conv.guide.attentionStatus.blocks": "needed to continue",
    "ob.conv.guide.attentionStatus.empty": "still empty",
    "ob.conv.guide.attentionStatus.decision": "needs a decision",
    "ob.conv.guide.attentionStatus.check": "worth a check",
    "ob.conv.activity.steps": "{count} steps",
    "ob.conv.showField": "Show me",
    "ob.conv.review.editDirectly": "Edit fields directly",
    "ob.conv.review.backToDossier": "Back to the dossier",
    "ob.conv.review.proposalFallback": "I could not load the prepared mapping. Review what I read directly; every field keeps its source.",
    "ob.conv.review.confirmFailed": "I could not save that yet: {detail} Fix it and accept again.",
    "ob.conv.review.confirmVersionSkew": "Your review just picked up newer information. Have a look, then press Continue again.",
    "ob.conv.review.confirmVersionSkewStuck": "Nothing has changed yet, so Continue would fail again. Have another look, or try in a moment.",
    "ob.conv.review.confirmNotReady": "This read has no draft to confirm yet. Check again when it finishes, or start a fresh read.",
    "ob.conv.review.confirmCheckFailed": "This read is confirmed, but I could not load the company it created. Try again shortly.",
    "ob.conv.artifact.empty": "Nothing read yet. Give me a website and this panel fills with sourced findings.",
    "ob.conv.results.continue": "Continue",
    "ob.conv.results.artifactTitle": "Setup recap",
    "ob.conv.results.artifactBody": "What your CRM starts with. Nothing here claims more than what actually happened.",
    "ob.conv.results.company": "Company profile confirmed for {name}. Everything stored carries its source.",
    "ob.conv.results.companyUnsaved": "Your company details are not saved yet. You can complete them later in Settings.",
    "ob.conv.results.voiceBuilt": "Your voice profile is built. Drafts will sound like you.",
    "ob.conv.results.voiceSkipped": "No voice profile yet. Drafts use a neutral starter voice, and you can build yours later in Settings.",
    "ob.conv.recap.back": "Welcome back. Here is where we stand.",
    "ob.conv.recap.company": "Your company profile for {name} is confirmed.",
    "ob.conv.recap.companyUnsaved": "Your company details are not saved yet. You can complete them in Settings.",
    "ob.conv.recap.voiceBuilt": "Your voice profile is built. Drafts can sound like you.",
    "ob.conv.recap.voiceSkipped": "You skipped the voice profile. Drafts use a neutral starter voice.",
    "ob.conv.recap.corpus": "Your corpus already holds {words} of your own words.",
    "ob.conv.recap.readTerminal": "Welcome back. I finished reading {host}: {count} findings with sources, ready below.",
    "ob.conv.recap.readReading": "Welcome back. I am still reading {host}. Pages so far: {pages}.",
    "ob.conv.recap.readFailed": "Welcome back. My earlier read of {host} did not finish. Give me a website again, or tell me directly.",
    "ob.conv.recap.readDeferred": "Welcome back. My read of {host} is paused for now. Give me a website again, or tell me directly.",
    "ob.conv.connect.pick": "Pick a provider to see exactly what connecting does, or skip and connect later in Settings.",
    "ob.conv.connect.skip": "Skip connecting for now",
    "ob.conv.linkedin.cardBody": "Turns your network into accounts and contacts, and flags it when a connection changes jobs.",
    "ob.conv.linkedin.limitsToggle": "What Margince can and cannot see",
    "ob.conv.linkedin.scope1Lead": "Your connection list \u2014",
    "ob.conv.linkedin.scope1Rest": "name, position, company and the date you connected.",
    "ob.conv.linkedin.scope2Lead": "Nothing else.",
    "ob.conv.linkedin.scope2Rest": "No messages, no posts, no who-viewed-you, no activity.",
    "ob.conv.linkedin.scope3Lead": "Your network stays yours.",
    "ob.conv.linkedin.scope3Rest": "It is attributed to you, never to the company, and disconnecting removes it.",
    "ob.conv.linkedin.scope4Lead": "Nobody is contacted.",
    "ob.conv.linkedin.scope4Rest": "Connecting sends no invitations and no messages, ever.",
    "ob.conv.linkedin.neverContacts": "Your connections never become contacts. They answer one question: who here already knows them?",
    "ob.conv.linkedin.profileLabel": "Your LinkedIn profile URL",
    "ob.conv.linkedin.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "ob.conv.linkedin.profileWhy": "So the network is attributed to you: \u201CAnna knows them\u201D, never \u201Cthe company knows them\u201D.",
    "ob.conv.linkedin.authorize": "Authorize with LinkedIn",
    "ob.conv.linkedin.appPending": "Our LinkedIn app is still awaiting approval, so nothing syncs yet. Upload Connections.csv in Settings.",
    "ob.conv.linkedin.skip": "Skip LinkedIn for now",
    "ob.conv.linkedin.connected": "LinkedIn authorized. Your connections will sync as soon as the app is approved.",
    "ob.conv.linkedin.skipped": "Skipped LinkedIn. You can connect it any time in Settings.",
    "ob.conv.connect.artifactTitle": "Inbox connection",
    "ob.conv.connect.artifactEmpty": "Pick a provider in the conversation and its connection panel opens here.",
    "ob.conv.next.decisionOne": "1 decision open",
    "ob.conv.next.build": "Ready to build your voice",
    // The setup rail: five stops, one word each. Long enough to name the step,
    // short enough that five of them fit a column at 10px.
    "ob.rail.read": "Read",
    "ob.rail.confirm": "Confirm",
    "ob.rail.voice": "Voice",
    "ob.rail.ready": "Ready",
    "ob.rail.connect": "Connect",
    // --- the gate: the first screen after sign-in -------------------------
    // One question and nothing else. Nobody should meet the whole tool on their
    // first screen, so the gate names what it will do, what it costs the reader
    // (two minutes), and who decides (they do) — then asks once.
    "ob.gate.title": "Hi {name}, I am the Margince AI.",
    "ob.gate.titleAnonymous": "I am the Margince AI.",
    "ob.gate.sub": "I read your site and draft your company profile. You approve before anything is saved. About two minutes.",
    "ob.gate.trustToggle": "How this works",
    "ob.gate.trustBody": "I read only public pages. Nothing is saved until you confirm it, and nothing is ever sent without your approval.",
    "ob.gate.field": "Your website address",
    "ob.gate.placeholder": "yourcompany.com",
    "ob.gate.submit": "Read my site",
    "ob.gate.altPrompt": "No website handy?",
    "ob.gate.altAction": "Enter the details yourself",
    "ob.gate.invalidUrl": "That does not look like a web address. Try it as yourcompany.com.",
    // One string for two failures that look identical to the reader: the request
    // to start never landed, or the read started and did not finish. {detail} is
    // the server's own guidance and may be empty, so the sentence has to stand
    // without it.
    "ob.gate.startFailed": "I could not read that site. {detail} Try another address, or enter the details yourself.",
    // A deferred read is shelved, not broken: the server will come back to it. So
    // this says what is true and names both doors, without asking the reader to
    // fix anything.
    "ob.gate.readPaused": "That read is paused. {detail} It resumes on its own \u2014 or give me another address, or type it in.",
    // --- the read theatre -------------------------------------------------
    // Volume made visible. The wire gives no page-count denominator, so every
    // number here is an open count — never "14 of 18", never a bar with a known
    // end, because inventing the total would be inventing data.
    "ob.scan.title": "Reading {host}",
    "ob.scan.sub": "Every fact keeps the page it came from, so you can check anything I claim.",
    "ob.scan.doneTitle": "Read {host}",
    "ob.scan.doneSub": "{facts} facts and {fields} profile fields, each with the page it came from. Opening your review.",
    "ob.scan.phaseCrawling": "Fetching pages",
    "ob.scan.phaseExtracting": "Working out what you sell",
    "ob.scan.phaseQueued": "Queued, starting shortly",
    "ob.scan.phaseDeferred": "Paused for now",
    "ob.scan.pagesRead": "{pages} pages read",
    "ob.scan.pagesSkipped": "{count} skipped",
    "ob.scan.factsSoFar": "{count} facts so far",
    "ob.scan.stillReading": "still reading",
    "ob.scan.pageStripLabel": "Pages read so far",
    "ob.scan.logLabel": "The pages I am walking, newest first",
    "ob.scan.pageFetched": "{url} \u2014 read",
    "ob.scan.pageSkipped": "{url} \u2014 skipped: {reason}",
    "ob.scan.pageFailed": "{url} \u2014 could not be read: {reason}",
    "ob.scan.pageNoReason": "no reason recorded",
    "ob.scan.pageStatusFetched": "read",
    "ob.scan.pageStatusSkipped": "skipped: {reason}",
    "ob.scan.pageStatusFailed": "could not be read: {reason}",
    "ob.scan.skipReason.robots": "the site asked me not to read it",
    "ob.scan.skipReason.offDomain": "it lives on another domain",
    "ob.scan.skipReason.pageCap": "I had already read as many pages as one read allows",
    "ob.scan.skipReason.byteCap": "this read had already taken in as much text as it allows",
    "ob.scan.skipReason.unreadable": "I could not read the page",
    "ob.scan.transparency": "Transparency",
    "ob.scan.costLine": "{calls} calls \xB7 {tokens} tokens \xB7 {cost}",
    "ob.scan.costPending": "no model calls billed yet",
    "ob.scan.costUnpriced": " \xB7 unpriced usage exists",
    // --- the live panel: the sourced record building itself ----------------
    "ob.live.headReading": "Reading {host}",
    "ob.live.headDone": "Read {host}",
    "ob.live.nothingSaved": "Nothing is saved yet. I will show you everything when I am done.",
    "ob.live.summaryHeading": "Here is what I understood",
    "ob.live.summaryYouAre": "You are",
    "ob.live.summaryYouSell": "You sell",
    "ob.live.summaryYouSellTo": "You sell to",
    "ob.live.summaryVolume": "{facts} facts from {pages} pages, already filled in. Open any section to check it.",
    "ob.live.stepWebsite": "From reading your website",
    "ob.live.stepVoice": "Your writing voice",
    "ob.live.stepConnect": "Inbox and calendar",
    "ob.live.stateDone": "done",
    "ob.live.stateNow": "in progress",
    "ob.live.stateWaiting": "waiting",
    "ob.live.review": "Review",
    "ob.live.hide": "Hide",
    "ob.live.countFields": "{count} fields",
    "ob.live.countFacts": "{count} facts",
    "ob.live.countPeople": "{count} lead proposals",
    "ob.live.countPages": "{read} read \xB7 {skipped} skipped",
    "ob.live.cardIdentity": "Company identity",
    "ob.live.cardPositioning": "Positioning and sales angle",
    "ob.live.cardPeople": "People found",
    "ob.live.cardCoverage": "What I read, and what I skipped",
    "ob.live.cardVoice": "Voice profile",
    "ob.live.cardConnect": "Connected",
    "ob.live.voiceNotBuilt": "not built yet",
    "ob.live.connectNone": "nothing connected",
    "ob.live.noValue": "\u2014",
    "ob.live.peopleEmpty": "Nobody yet. I only propose a person when the page gives a name and a role.",
    "ob.live.coverageWarning": "Warning",
    // A bounded read has to say it was bounded: the page counts beside it
    // otherwise read as the whole site.
    "ob.live.coverageStopped": "Stopped early",
    "ob.live.stoppedPageCap": "I reached the page limit for one read, so there is more of your site I did not open.",
    "ob.live.stoppedByteCap": "I reached the size limit for one read, so there is more of your site I did not open.",
    "ob.live.stoppedBudget": "I reached the budget for one read, so there is more of your site I did not open.",
    "ob.live.stoppedDeadline": "I ran out of time for one read, so there is more of your site I did not open.",
    "ob.live.coverageSkipped": "Skipped",
    "ob.live.coverageFailed": "Could not read",
    "ob.live.coverageClean": "Every page I tried came back. Nothing was skipped and nothing failed.",
    // --- facts: preview card and the full table ----------------------------
    "ob.facts.title": "Facts",
    "ob.facts.catCompany": "Company",
    "ob.facts.catOffering": "Offering",
    "ob.facts.catMarket": "Market",
    "ob.facts.catSignal": "Signal",
    "ob.facts.catAll": "All",
    "ob.facts.mixLabel": "Facts by category",
    "ob.facts.selected": "{selected} of {total} will be saved",
    "ob.facts.selectAll": "Select all",
    "ob.facts.clearAll": "Clear all",
    "ob.facts.previewNote": "Showing the {count} highest-confidence facts.",
    "ob.facts.openTable": "Open the full table",
    "ob.facts.tableTitle": "All facts I read",
    "ob.facts.search": "Search facts",
    "ob.facts.hits": "{hits} of {total}",
    "ob.facts.colSave": "Save",
    "ob.facts.colCategory": "Category",
    "ob.facts.colFact": "Fact",
    "ob.facts.colSource": "Source",
    "ob.facts.colConfidence": "Confidence",
    "ob.facts.rowSave": "Save the fact: {fact}",
    "ob.facts.noMatch": "Nothing matches that search.",
    // The card only mounts once the read has settled, so its empty state reports a
    // finished search that found nothing — not one still in progress.
    "ob.facts.empty": "I read the site but pulled no separate facts out of it. What I did learn is in the sections above, each with its source.",
    "ob.facts.close": "Done",
    "ob.facts.closeTable": "Close the table",
    "ob.facts.capReached": "You can save up to {max} facts. Clear one to make room for another.",
    // --- the payoff: what two minutes actually bought ----------------------
    // Counts, not congratulation. Every cell is a real number off the wire, and
    // a cell with no number says so rather than showing a zero that looks earned.
    // Two leads for one moment. The first is only true when the install really was
    // empty minutes ago; a setup picked up across days is the supported path, and
    // the payoff above all else may not overstate.
    "ob.payoff.lead": "Minutes ago this was an empty install.",
    "ob.payoff.leadResumed": "This started as an empty install.",
    "ob.payoff.factsRead": "facts read",
    "ob.payoff.factsConfirmed": "facts you confirmed",
    "ob.payoff.peopleFound": "people found",
    "ob.payoff.profileFields": "profile fields",
    "ob.payoff.voiceWords": "words in your voice",
    "ob.payoff.pagesRead": "pages read",
    "ob.payoff.voiceNotTrained": "voice not trained yet",
    "ob.payoff.body": "Everything in there is yours to correct, and every value still points at the page it came from.",
    "ob.payoff.defaults": "I wait for your yes, and never overwrite what you typed. Both change in Settings \u2192 Autonomy.",
    "ob.payoff.seats": "The one thing left is your colleagues. Seats are billed, so you create them in Settings \u2192 People.",
    "ob.payoff.understood": "Understood",
    // --- the handoff into the app -----------------------------------------
    "ob.enter.cta": "Enter Margince",
    "ob.enter.assembling": "Assembling your workspace",
    // --- the mailbox backread ---------------------------------------------
    // A separate operation from connecting, and the copy has to keep them
    // separate: connecting grants access, the backread spends budget reading
    // history. Read-only, and it writes nothing until the reader approves.
    "ob.backread.heading": "How far back should I read?",
    "ob.backread.window3m": "3 months \u2014 recent context",
    "ob.backread.window6m": "6 months \u2014 recommended",
    "ob.backread.window12m": "12 months \u2014 full sales cycle",
    "ob.backread.estimate": "About {messages} messages in that window.",
    "ob.backread.estimateHeuristic": "Estimated from the mailbox, not counted yet.",
    "ob.backread.estimateCost": "Roughly {cost} in model calls.",
    "ob.backread.estimateFailed": "I could not estimate that window: {detail} You can still start, or pick another.",
    "ob.backread.note": "The backread only reads. You see every person and company I found before anything is written.",
    "ob.backread.start": "Connect and read",
    "ob.backread.startFailed": "I could not start the backread: {detail} Try again, or continue and start it later in Settings.",
    "ob.backread.running": "Reading your mailbox",
    "ob.backread.runningNote": "You can leave this running and keep working. I pick it up where I left off.",
    "ob.backread.queued": "Queued. It starts in a moment.",
    "ob.backread.progress": "{scanned} of about {total} messages",
    "ob.backread.progressNoTotal": "{scanned} messages so far",
    "ob.backread.tallyMessages": "messages read",
    "ob.backread.tallyCaptured": "kept",
    "ob.backread.tallySkipped": "ignored",
    "ob.backread.tallyPeople": "people found",
    "ob.backread.tallyCompanies": "companies found",
    "ob.backread.doneHeading": "Here is what is in there.",
    "ob.backread.doneNote": "Nothing is written yet. Everything I found waits for your review in the inbox.",
    "ob.backread.failed": "The backread stopped: {detail} Your connection is fine \u2014 you can start it again in Settings.",
    "ob.backread.cancelled": "I stopped reading. Nothing was written.",
    "ob.backread.cancelledPartial": "I stopped reading. What was already captured stays \u2014 it is waiting for you in the inbox.",
    "ob.backread.cancelFailed": "I could not stop the read: {detail} Try again \u2014 it keeps running meanwhile.",
    "ob.backread.detailUnavailable": "Something unexpected went wrong.",
    "ob.backread.cancel": "Stop reading",
    "ob.backread.explore": "Explore Margince meanwhile",
    "ob.backread.skip": "Do not read history now",
    "auth.title": "Margince",
    "auth.checking": "Checking your session\u2026",
    "auth.pageTitle": "Sign in \xB7 Margince",
    "auth.loginTitle": "Sign in to Margince",
    // Short declaratives rather than one comma-joined sentence (VOICE-RULE-1):
    // each clause is a separate fact about the installation, and a reader who
    // stops after the first has still read a true sentence. Two of them, not
    // three — "Margince runs on your own server" is a claim about the product,
    // and someone at a login screen is here to get in. What is left is the
    // provisioning fact (A97, invite-only): what to do when there is no sign-up
    // link.
    "auth.loginSub": "Accounts come from your administrator. There is no self-signup.",
    "auth.coreDisclosure": "Margince \xB7 AI system",
    "auth.coreBoundary": "I can only use your context after Margince verifies that it's you.",
    // The scope of the context the statement above is about. Bounded on purpose:
    // "nothing else" is what keeps it a limit rather than a list of capabilities,
    // which is what the artifact's version of this line was.
    "auth.coreScope": "That context is your mail, your calendar, and what I can read on the open web. Nothing else, and nothing without your permission.",
    "auth.corePermission": "I use your permissions.",
    "auth.coreCites": "I cite what I find.",
    "auth.coreWaits": "I wait before taking external action.",
    // The fourth limit. The mockup's five became four, and one that did not
    // travel says why: "enriches records from sources it names" is a capability
    // claim, and ADR-0076 Decision 2 admits only limits. This one is a limit.
    "auth.coreMarks": "I mark every value I wrote.",
    "auth.coreConfigured": "Configured",
    "auth.coreUnconfigured": "AI not configured",
    "auth.coreStillWorks": "The CRM still works.",
    "auth.coreDevelopment": "Development AI",
    "auth.coreModeCloud": "cloud routing",
    "auth.coreModeLocal": "local routing",
    "auth.coreModeHybrid": "hybrid routing",
    "auth.coreModeNone": "no model routing",
    "auth.coreModeDevelopment": "offline development path",
    "auth.coreProviderAnthropic": "Anthropic",
    "auth.coreProviderGemini": "Gemini",
    "auth.coreProviderOllama": "Ollama",
    "auth.coreProviderOpenAI": "OpenAI",
    "auth.coreProviderCompatible": "compatible provider",
    "auth.coreProviderVllm": "vLLM",
    // The shortest label that still names the field (VOICE-RULE-1), pinned by the
    // login spec §7.1/§7.2 (Amendment 4) and reconciling
    // single-organization-auth-concept.md §12, which already drew "Email".
    "auth.email": "Email",
    // A placeholder is an EXAMPLE, never an instruction and never the label
    // again. "Enter your email" in a placeholder is a label that disappears.
    // The address is the login spec §7.2's, and the reserved example domain
    // rather than a plausible one: `company.com` belongs to somebody.
    "auth.emailPlaceholder": "name@example.com",
    "auth.password": "Password",
    "auth.passwordPlaceholder": "Password",
    "auth.passwordHint": "at least 12 characters",
    "auth.showPassword": "Show password",
    "auth.hidePassword": "Hide password",
    "auth.capsLock": "Caps Lock is on",
    // NOT the label of a served provider button. A real installation's button text
    // is `oidc_providers[].label` off the wire, server-owned, and the client never
    // composes it. This is what the ui-preview fixture uses to stand in for that
    // server in the reader's own language — see app/ui-preview.ts.
    "auth.continueWith": "Continue with {brand}",
    // Labels the password path, not the provider buttons above it: where the
    // installation runs SSO, the form beneath this divider is the fallback door.
    "auth.orDivider": "or",
    // §7.1 verbatim. The noun is "organization", not "workspace": ADR-0061/A107
    // keeps `workspace` internal and §7.3 removed it from authentication. And the
    // line states that ACCESS is restricted, never that data is safe, encrypted or
    // compliant — VOICE-RULE-7 rules those out here, because they are outcome
    // claims the installation's own configuration can contradict, on the screen a
    // CISO reads on the way in.
    "auth.legalProtected": "Access to this organization is restricted.",
    "auth.legalTerms": "Terms",
    "auth.legalPrivacy": "Privacy",
    "auth.signIn": "Sign in",
    "auth.signingIn": "Signing in\u2026",
    "auth.failed": "That didn't work",
    "auth.errCredentials": "We couldn't sign you in. Check your email and password and try again.",
    "auth.errRateLimited": "Too many sign-in attempts. Wait a moment and try again.",
    "auth.errUnreachable": "Margince couldn't be reached. Check your connection and try again.",
    "auth.retry": "Try again",
    "auth.noticeSignedOut": "You have been signed out.",
    "auth.noticeSessionExpired": "Your session expired. Sign in again to continue.",
    "auth.connectionTitle": "Margince couldn't be reached",
    "auth.connectionBody": "Check your connection and try again. If the problem persists, the server may be restarting.",
    "auth.unavailableTitle": "Installation not ready",
    "auth.unavailableBody": "This Margince installation isn't ready to sign you in. An operator needs to complete or repair the setup.",
    "auth.forgotLink": "Forgot password?",
    "auth.forgotTitle": "Reset your password",
    // Two sentences, sentence-cased, with no dash. VOICE-RULE-5 forbids an em or
    // en dash anywhere in user-facing copy, and a lowercase opening mid-surface
    // reads as a fragment rather than as a sentence. Same for auth.resetSub.
    "auth.forgotSub": "Enter your email. If it has an account, a reset link is on its way.",
    "auth.sendResetLink": "Send reset link",
    "auth.forgotSentTitle": "Check your inbox",
    "auth.forgotSentBody": "If that address has an account, a reset link is on its way. It expires in one hour.",
    "auth.resetTitle": "Choose a new password",
    "auth.resetSub": "Your link is valid. Choose a new password.",
    "auth.newPassword": "New password",
    "auth.setNewPassword": "Set new password",
    "auth.resetFailed": "That reset link is invalid, used, or expired.",
    // The password was refused, not the link — so the link is still good and the
    // user must not be sent to replace it.
    "auth.resetRejectedPassword": "That password was refused. Choose a different one and try again.",
    // Neither the link's fault nor the user's: the token is untouched, so retrying
    // the same one is the right advice. Two sentences, no dash (VOICE-RULE-5).
    "auth.resetServerFailed": "We couldn't set your password just now. Your link is still valid, so try again in a moment.",
    // Its own key rather than auth.errRateLimited, which says "sign-in attempts":
    // this user is setting a password, not signing in, and copy that names the
    // wrong action reads as the wrong error.
    "auth.resetRateLimited": "Too many attempts. Wait a moment, then set your password again.",
    "auth.requestNewLink": "Request a new link",
    "auth.askAdminForNewLink": "Ask your administrator for a new set-password link.",
    "auth.resetDoneTitle": "Password updated",
    "auth.resetDoneBody": "Your password is changed and every other session is signed out. Sign in with the new password.",
    "auth.backToLogin": "Back to sign in",
    "auth.signOut": "Sign out",
    "client.back": "Back to Margince",
    "client.title": "Margince alongside your inbox",
    "client.sub": "the extension surface \u2014 shell-free, record-aware",
    "client.sender": "Sender",
    "client.lookup": "Look up",
    "client.open360": "Open the 360",
    "client.unknown": "Not in your workspace yet.",
    "client.unknownDetail": "This sender matches no contact you can see. Nothing was fetched from anywhere else.",
    "client.createLead": "Capture as lead",
    "client.isolation": "talks only to YOUR workspace",
    "client.attribution": "Every capture is attributed and auditable.",
    "book.title": "Book a meeting",
    "book.sub": "live availability from the connected calendar",
    "book.min15": "15 min",
    "book.min30": "30 min",
    "book.min60": "60 min",
    "book.attendee": "Attendee email",
    "book.welcomeBack": "Recognized: {name}",
    "book.subject": "Meeting via Margince",
    "book.confirmed": "Booked. The invite is on its way.",
    "book.failed": "Booking didn't go through \u2014 nothing was scheduled.",
    "book.publicSub": "pick a slot \u2014 no account needed",
    "book.name": "Your name",
    "book.email": "Your email",
    "book.consentWording": "I agree that my name and email are stored to arrange and follow up on this meeting.",
    "prefs.title": "Choose what you hear from us",
    "prefs.sub": "Each purpose is separate \u2014 this isn't all-or-nothing. Transactional messages can't be switched off here, because you need them; everything else is yours to control.",
    "prefs.invalidLink": "This link is no longer valid. Preference links expire and can be withdrawn \u2014 ask for a fresh one from any recent email.",
    "prefs.rateLimited": "Too many attempts from here just now. Wait a minute and reload.",
    "prefs.subscribed": "Subscribed",
    "prefs.notSubscribed": "Not subscribed \u2014 you receive nothing for this purpose",
    "prefs.alwaysOn": "always on",
    "prefs.lockedWhy": "Transactional \u2014 exempt from opt-out.",
    "prefs.notSaved": "Not saved yet.",
    "prefs.savePending": "Pending: {changes}.",
    "prefs.saveProof": "We record the exact wording you saw and a timestamp as proof \u2014 then it applies to every future send.",
    "prefs.save": "Save preferences",
    "prefs.discard": "Discard",
    "prefs.partialSave": "Something went wrong part-way. Some of your choices may have been saved \u2014 we've reloaded your current settings so you can see exactly where you stand.",
    "prefs.wordingGeneric": '"Send me {label}."',
    "prefs.wording.marketing_email": '"Send me product updates & occasional marketing email."',
    "prefs.wording.events": '"Send me event & webinar invitations."',
    "prefs.unsubscribeAll": "Unsubscribe from all marketing",
    "prefs.unsubscribeAllHint": "Prefer to stop all non-essential mail at once? You'll still get transactional messages.",
    "prefs.oneClickDone": "Done \u2014 you're off our marketing email. It takes effect immediately across every campaign.",
    "prefs.oneClickAlreadyOff": "Nothing to do \u2014 these were already off.",
    "prefs.undo": "Undo \u2014 keep receiving marketing",
    "prefs.undoExplicit": "Re-subscribing is an explicit opt-in \u2014 we won't silently turn it back on. Save below to record your consent, or discard.",
    "auto.sub": "a closed catalog \u2014 pick a type, set its parameters, enable it",
    "auto.readOnly": "Read-only view \u2014 you do not have permission to change automations.",
    "auto.catalog": "Starter library",
    "auto.catalogSub": "the closed set of automation types",
    "auto.instances": "Configured automations",
    "auto.use": "Use template",
    "auto.name": "Name",
    "auto.create": "Create",
    "auto.createdPaused": "Created paused \u2014 nothing runs until you enable it.",
    "auto.enable": "Enable",
    "auto.pause": "Pause",
    "auto.delete": "Delete",
    "auto.statusEnabled": "enabled",
    "auto.statusPaused": "paused",
    "auto.runs.open": "Runs",
    "auto.runs.title": "Run history",
    "auto.runs.filterAll": "All",
    "auto.runs.filterFired": "Fired",
    "auto.runs.filterFailed": "Failed",
    "auto.runs.filterBlocked": "Blocked",
    "auto.runs.filterSkipped": "Skipped",
    "auto.runs.filterQueued": "Queued for approval",
    "auto.runs.empty": "This automation hasn't fired yet.",
    "auto.runs.emptyFiltered": "No runs with this outcome.",
    "auto.runs.needsApproval": "needs approval",
    "auto.runs.why": "Why",
    "auto.runs.target": "Target",
    "auto.runs.result": "Result",
    "auto.runs.reason": "Reason",
    "auto.runs.outcomeFired": "fired",
    "auto.runs.outcomeFailed": "failed",
    "auto.runs.outcomeBlocked": "blocked",
    "auto.runs.outcomeSkipped": "skipped",
    "auto.runs.outcomeQueued": "queued",
    "auto.preview.open": "Preview",
    "auto.preview.title": "Dry-run blast radius",
    "auto.preview.window": "Window",
    "auto.preview.window7": "7d",
    "auto.preview.window30": "30d",
    "auto.preview.window90": "90d",
    "auto.preview.matchesNow": "Matches now: {n}",
    "auto.preview.wouldFire": "Would fire: ~{n} / {days}d",
    "auto.preview.notComputable": "Trailing estimate not computable",
    "auto.preview.hidden": "{n} hidden \u2014 no access",
    "auto.preview.explainer": "A read-only dry run \u2014 no records are changed and nothing is sent.",
    "strength.title": "Relationship strength",
    "strength.score": "Score {score}/100",
    "strength.bucket.dormant": "Dormant",
    "strength.bucket.weak": "Weak",
    "strength.bucket.warm": "Warm",
    "strength.bucket.strong": "Strong",
    "strength.factor.recency": "Recency",
    "strength.factor.frequency": "Frequency",
    "strength.factor.reciprocity": "Reciprocity",
    "strength.factor.direction": "Direction",
    "strength.lastInteraction": "Last interaction: {when}",
    "strength.none": "No interactions yet",
    "strength.inout": "{in} in \xB7 {out} out (90d)",
    "strength.computedFrom": "Computed from {count} activities",
    // The relationship-graph cards (ADR-0078). The colleague bands are PO-F-3b's
    // own vocabulary and deliberately differ from the workspace-wide card's:
    // the two measure different things and must not read as comparable.
    "network.title": "Who here knows them",
    "network.empty": "Nobody here has recorded contact with this person yet.",
    "network.interactions": "{count} interactions (90 days)",
    "network.neverSpoken": "No recorded contact",
    "network.bucket.none": "No contact",
    "network.bucket.weak": "Weak",
    "network.bucket.moderate": "Moderate",
    "network.bucket.strong": "Strong",
    "coverage.title": "Coverage",
    "coverage.clear": "Nothing flagged \u2014 this deal passes every coverage check.",
    "coverage.daysSinceTouch": "{days} days",
    "coverage.risk.single_threaded_theirs": "Single-threaded",
    "coverage.risk.single_threaded_ours": "Carried by one colleague",
    "coverage.risk.coverage_gap": "No engaged champion",
    "coverage.risk.champion_left": "Champion has left",
    "coverage.risk.stakeholder_left": "Stakeholder has left",
    "coverage.risk.going_cold": "Going cold",
    "cf.title": "Custom fields",
    "cf.formSection": "Custom fields",
    "cf.subtitle": "Add a simple typed field to an object you already have \u2014 at runtime, no developer, no deploy. New objects and relationships still go through code.",
    "cf.object": "Object",
    "cf.obj.deal": "Deal",
    "cf.obj.organization": "Company",
    "cf.obj.person": "Contact",
    "cf.obj.lead": "Lead",
    "cf.onObject": "Custom fields on {object}",
    "cf.coreExcluded": "Core fields are not shown \u2014 they aren't editable here",
    "cf.col.field": "Field",
    "cf.col.type": "Type",
    "cf.col.addedBy": "Added by",
    "cf.addedByYou": "You",
    "cf.addedByAdmin": "Admin",
    "cf.empty.deal": "No custom fields on Deal yet. Add one below if you track something we didn't ship.",
    "cf.empty.organization": "No custom fields on Company yet. Add one below if you track something we didn't ship.",
    "cf.empty.person": "No custom fields on Contact yet. Core fields cover the contact record; add one below if you track more.",
    "cf.empty.lead": "No custom fields on Lead yet. A field you add here also appears once a lead is promoted to a contact.",
    "cf.type.text": "Text",
    "cf.type.number": "Number",
    "cf.type.date": "Date",
    "cf.type.currency": "Currency",
    "cf.type.picklist": "Picklist",
    "cf.type.boolean": "Yes / No",
    "cf.builder.addTo": "Add a field to {object}",
    "cf.builder.noCode": "no code",
    "cf.builder.intro": "A new field is a real column on the existing table \u2014 it filters, reports, exports, and is in the API like any core field. It is not a new object.",
    "cf.label": "Label",
    "cf.apiKey": "API key",
    "cf.apiKeyHint": "Auto-derived, immutable once live. Prefixed cf_ so it never collides with a core field.",
    "cf.typeLabel": "Type",
    "cf.currencyCode": "Currency code",
    "cf.currencyHint": "Three-letter ISO-4217 code (e.g. EUR, USD). Money is stored to the cent.",
    "cf.options": "Options",
    "cf.addOption": "Add option",
    "cf.removeOption": "Remove option",
    "cf.optionPlaceholder": "Option label",
    "cf.lastOptionBlocked": "A picklist needs at least one option",
    "cf.gate.title": "Adding a field is gated.",
    "cf.gate.body": "On confirm it becomes a live column on every {object} \u2014 on the 360, in search & filters, lists, export, and the API. The add is written to the audit trail.",
    "cf.refuse.title": "That looks like a new object or relationship, not a field.",
    "cf.refuse.body": "This builder adds simple fields to existing records only. A new object, a link between objects, or a calculated roll-up is a structural change \u2014 it ships as a reviewed change to Margince in a new version, done by people, not by the product editing its own code.",
    "cf.refuse.route": "Route it through the development path \u2014 your own engineers, an implementation partner, or Gradion services.",
    "cf.confirm": "Confirm & add field",
    "cf.reset": "Reset",
    "cf.writing": "writing\u2026",
    "cf.added": 'Field "{label}" added \u2014 live on 360, filters, export & API',
    "cf.edit": "Edit label",
    "cf.archive": "Archive field",
    "cf.archived": '"{label}" archived \u2014 hidden from new records, retained in audit & history (reversible)',
    "cf.renamePrompt": "New label",
    "cf.renamed": 'Renamed to "{label}"',
    "cf.audit.title": "Recent field changes",
    "cf.audit.empty": "No custom-field changes yet.",
    "cf.audit.loading": "Loading recent changes\u2026",
    "cf.audit.error": "Could not load recent changes \u2014 retry shortly.",
    "cf.audit.footer": "Every add / edit / archive is recorded permanently in the audit log.",
    "cf.noPermission": "You have read-only access to custom fields \u2014 the builder and the edit and archive controls are disabled.",
    "cf.retired": "Retired",
    "cf.propagate.title": "Where a new field shows up",
    "cf.propagate.360": "On the record 360 view",
    "cf.propagate.filters": "In search & filters",
    "cf.propagate.list": "As a list / report column",
    "cf.propagate.export": "In CSV export",
    "cf.propagate.api": "On the public REST / MCP API",
    "nav.customFields": "Custom fields",
    "settings.customFields": "Custom fields",
    "settings.customFieldsSub": "Add a typed field to a core object \u2014 no code, no deploy.",
    "settings.openCustomFields": "Open custom fields",
    "settings.tab.account": "Account",
    "settings.tab.company": "Company context",
    "settings.tab.ai": "AI & autonomy",
    "settings.tab.data": "Data model",
    "settings.tab.catalog": "Catalog",
    "settings.tab.rates": "Rates & costs",
    "settings.tab.privacy": "Privacy & consent",
    "settings.tab.audit": "Audit log",
    "settings.tab.voice": "Voice DNA",
    "settings.tab.integrations": "Integrations",
    "settings.tab.overlay": "Overlay",
    "settings.group.you": "You",
    "settings.group.org": "Organization",
    "settings.rates.fxTitle": "Currency rates",
    "settings.rates.fxIntro": "Exchange rates that convert foreign-currency amounts to your base currency. New rates take effect today or later; past rates are never changed.",
    "settings.rates.fxAdd": "Set rate",
    "settings.rates.fxEmpty": "No currency rates yet.",
    "settings.rates.fxModalTitle": "Set a currency rate",
    "settings.rates.rateToBase": "Rate (to base currency)",
    "settings.rates.modelTitle": "AI model costs",
    "settings.rates.modelIntro": "Per-model prices in USD per 1M tokens, used to estimate AI spend. Transparency only \u2014 prices never change how models are routed.",
    "settings.rates.modelAdd": "Add model rate",
    "settings.rates.modelEmpty": "No model rates yet.",
    "settings.rates.modelModalTitle": "Set a model price",
    "settings.rates.setRate": "Save",
    "settings.rates.refresh": "Refresh from sources",
    "settings.rates.refreshEnqueued": "Refresh requested \u2014 any proposed changes will appear in the inbox.",
    "settings.rates.colFrom": "From",
    "settings.rates.colRate": "Rate (\u2192{base})",
    "settings.rates.colEffective": "Effective",
    "settings.rates.colProvider": "Provider",
    "settings.rates.colModel": "Model",
    "settings.rates.colInput": "Input $/M",
    "settings.rates.colOutput": "Output $/M",
    "settings.rates.colCacheRead": "Cache read $/M",
    "settings.rates.colCacheWrite": "Cache write $/M",
    "settings.voice.title": "Voice DNA",
    "settings.voice.intro": "Your personal writing voice. It shapes drafts made for you, stays private to you, and only learns from sources you add.",
    "settings.voice.emptyTitle": "No Voice DNA yet",
    "settings.voice.emptyBody": "Add a few writing samples below and build your Voice DNA \u2014 or do it during onboarding.",
    "settings.voice.status.collecting": "Collecting",
    "settings.voice.status.ready": "Ready",
    "settings.voice.status.stale": "Needs a rebuild",
    "settings.voice.bandThin": "thin",
    "settings.voice.bandGood": "good",
    "settings.voice.bandRich": "rich",
    "settings.voice.bandSharp": "sharp",
    "settings.voice.version": "version {n}",
    "settings.voice.derivedLabel": "Your derived voice",
    "settings.voice.derivedEmpty": "Not built yet \u2014 add samples and build to see your derived voice.",
    "settings.voice.personalityLabel": "Your preferences",
    "settings.voice.personalityPlaceholder": "Notes on how you want to sound \u2014 kept exactly as you write them; the model never overwrites this.",
    "settings.voice.savePreferences": "Save preferences",
    "settings.voice.corpusLabel": "Writing samples",
    "settings.voice.meter": "{count} of {target} words",
    "settings.voice.register.email": "email",
    "settings.voice.register.social": "social",
    "settings.voice.register.long_form": "long-form",
    "settings.voice.register.spoken": "spoken",
    "settings.voice.register.general": "general",
    "settings.voice.bandDrop": "Removing this drops your voice from {from} to {to}. Confirm by activating remove again.",
    "voice.insights.avoidLabel": "What your voice avoids",
    "voice.insights.voiceScore": "voice match {pct}%",
    "voice.insights.next.addTranscript": "Add a call or meeting transcript \u2014 spoken words are your highest-signal source.",
    "voice.insights.next.addEmail": "Add sent emails \u2014 they are the primary source for how you write at work.",
    "voice.insights.next.addWords": "Add roughly {count} more words to reach the sharp band.",
    "voice.insights.next.atTarget": "Your corpus is at target; keep it fresh by adding recent writing occasionally.",
    "voice.status.active": "active",
    "voice.status.candidate": "awaiting review",
    "voice.status.superseded": "superseded",
    "voice.status.rejected": "rejected",
    "voice.classification.routine": "routine change",
    "voice.classification.material": "material change",
    "voice.outcome.autoActivated": "activated automatically",
    "voice.outcome.reviewRequired": "review required",
    "voice.outcome.manuallyActivated": "activated by you",
    "voice.outcome.rejected": "rejected",
    "voice.outcome.rollback": "restored",
    "voice.history.versionRow": "v{n} \xB7",
    "voice.history.loadMore": "Show older entries",
    "voice.insights.provenance": "Built from your corpus \xB7 v{n}",
    "voice.insights.statWords": "Words: {count}",
    "voice.insights.statSources": "Sources: {count}",
    "voice.insights.statSentence": "\u2248{count} words per sentence",
    "voice.insights.thinkingLabel": "How you think",
    "voice.insights.movesLabel": "Your signature moves \u2014 in your own words",
    "voice.insights.samplesLabel": "Sample drafts in your voice",
    "voice.insights.draftOnly": "draft only \u2014 never sent",
    "voice.insights.disclosure": "AI-assisted drafts; every send stays a human decision.",
    "voice.insights.nextBestLabel": "To make it better:",
    "voice.candidate.title": "A new voice version (v{n}) is waiting for your review.",
    "voice.candidate.apply": "Use this version",
    "voice.candidate.reject": "Keep my current voice",
    "voice.history.label": "Versions and learning",
    "voice.history.empty": "No versions yet \u2014 build your voice first.",
    "voice.history.deltasLabel": "What changed",
    "voice.history.deltaRow": "v{from} \u2192 v{to}",
    "voice.history.learning": "Learning continuously \u2014 drafts served: {drafted} \xB7 edited before sending: {edited} \xB7 rejected: {rejected}.",
    "voice.history.rollback": "Restore version {n}",
    "settings.voice.corpusEmpty": "No samples yet.",
    "settings.voice.excluded": "excluded",
    "settings.voice.removeSource": "Remove sample",
    "settings.voice.pastedLabel": "Pasted writing",
    "settings.voice.addPlaceholder": "Paste an email, post, or anything you've written\u2026",
    "settings.voice.addSource": "Add sample",
    "settings.voice.addFirstLabel": "Your first writing sample",
    "settings.voice.addFirstCta": "Add it and start my Voice DNA",
    "settings.voice.buildsTitle": "Builds",
    "settings.voice.building": "Building\u2026",
    "settings.voice.rebuild": "Rebuild Voice DNA",
    "settings.voice.buildNeedsWords": "About {n} more words and I can build your first voice. Below that there is not enough of your writing to learn anything honest from.",
    "settings.voice.buildProvisional": "Enough to build from. About {n} more words gives the build a fuller picture of how you write.",
    "settings.voice.buildStatus.succeeded": "Voice DNA updated.",
    "settings.voice.buildStatus.failed": "The build didn't finish \u2014 try again.",
    "settings.voice.buildStatus.deferred": "Queued \u2014 it'll finish shortly and update automatically.",
    "settings.voice.buildStatus.pending": "Still building \u2014 this can take a moment; it'll update here when it's done.",
    "settings.tab.extensions": "Extensions",
    "extAccess.title": "Extensions & access",
    "extAccess.sub": "What each composed extension unit brought into this installation, and which role may use it. Admin-only.",
    "extAccess.adminOnly": "Extension access is available to admins only.",
    "extAccess.readOnly": "Your seat reads this page. Changing a grant needs a full seat.",
    "extAccess.empty": "No extension units are composed into this installation.",
    "extAccess.version": "Version {version}",
    "extAccess.openUnit": "Open the {name} page",
    "extAccess.noPage": "{name} is composed into the API, but this build of the app has no page for it \u2014 the app is probably older than the server.",
    "extAccess.brings.heading": "What this unit brings",
    "extAccess.brings.objects": "Permission objects",
    "extAccess.brings.routes": "Routes",
    "extAccess.brings.jobs": "Background jobs",
    "extAccess.brings.none": "None",
    "extAccess.grants.heading": "Who may use it",
    "extAccess.noObjects": "This unit registers no permission objects, so there is nothing to grant.",
    "extAccess.roleColumn": "Role",
    "extAccess.action.read": "Read",
    "extAccess.action.create": "Create",
    "extAccess.action.update": "Update",
    "extAccess.action.delete": "Delete",
    "extAccess.matrixCaption": "Who may do what with {object}",
    "extAccess.cell": "Allow {role} to {action} {object}",
    "extAccess.versionSkew": "Someone else changed this role while you were looking at it, so your change was not applied. The grants above are now the current ones \u2014 make the change again if you still want it.",
    "extAccess.systemRole": "Built-in role",
    "extAccess.nobodyReads": "No role holds read on {object}, so every member sees an empty screen where this extension should be. Grant read to at least one role below.",
    "settings.tab.users": "Users & roles",
    "users.title": "Users & roles",
    "users.sub": "Invite members, set roles, and deactivate access. Admin-only.",
    "users.empty": "No members yet.",
    "users.adminOnly": "Managing members is available to admins only.",
    "users.inviteTitle": "Invite a member",
    "users.inviteSub": "Add someone to this installation and pick the role they start with.",
    "users.membersTitle": "Members",
    "users.membersSub": "Everyone who holds a seat here, deactivated accounts included.",
    "users.memberCount.one": "{count} member",
    "users.memberCount.other": "{count} members",
    "users.emailLabel": "New member's email",
    "users.nameLabel": "New member's full name",
    "users.emailPlaceholder": "name@company.com",
    "users.namePlaceholder": "Full name",
    "users.deactivateConfirmTitle": "Deactivate {name}?",
    "users.deactivateConfirmBody": "They'll be signed out everywhere and their agent passports revoked immediately. You can reactivate them later, but they'll need to sign in again.",
    "users.deactivateAgentConfirmBody": "This is the workspace's agent identity. Deactivating it stops every job that runs with nobody behind it, extensions included, until you reactivate it. No person loses access \u2014 it signs in nowhere.",
    "users.agentSeat": "Agent",
    "users.agentSeatRole": "Acts under a passport, not a role",
    "users.roleLabel": "Role for the new member",
    "users.invite": "Invite",
    "users.setRole": "Set role\u2026",
    "users.setRoleFor": "Set role for {name}",
    "users.rolesHeld": "Holds {roles}. Choosing one replaces them all",
    "users.deactivate": "Deactivate",
    "users.reactivate": "Reactivate",
    "users.status.active": "Active",
    "users.status.deactivated": "Deactivated",
    "users.status.suspended": "Suspended",
    "users.role.admin": "Admin",
    "users.role.manager": "Manager",
    "users.role.rep": "Rep",
    "users.role.read_only": "Read-only",
    "users.role.ops": "Ops",
    "users.link.action": "Get set-password link",
    "users.link.title": "Set-password link for {name}",
    "users.link.pending": "Creating the link\u2026",
    // Two sentences, no dash (VOICE-RULE-5).
    "users.link.body": "Send this link to the member over a channel you trust. It works once and is shown only now. Close this and you can create a new one from their row.",
    "users.link.urlLabel": "Set-password link",
    "users.link.copy": "Copy link",
    "users.link.copied": "Copied",
    "users.link.copyFailed": "Could not copy automatically. Select the link and copy it.",
    "users.link.expires": "Expires {when}.",
    "users.link.failed": "The member was created, but the link could not be. They cannot sign in until you send them one.",
    "users.link.offline": "Could not reach the server. Check your connection and try again.",
    "users.link.retry": "Try again",
    "users.link.done": "Done",
    "settings.companyKicker": "Company intelligence",
    "settings.companyTitle": "What Margince knows about your company",
    "settings.companySub": "Keep the shared business context behind drafting, offers, search, and governed agents accurate. Every statement stays tied to who supplied it and where it came from.",
    "settings.companyTrust": "Confirmed knowledge only \u2014 website text never becomes instructions.",
    "settings.companyConfirmed": "confirmed statements",
    "settings.companyWebsite": "Public company website",
    "settings.companyWebsiteRequired": "Add a company website before refreshing.",
    "settings.companyRefresh": "Refresh from website",
    "settings.companyEssentials": "The three essentials",
    "settings.companyPositioning": "Positioning, buyers, and sales motion",
    "settings.companyIdentity": "Identity and legal details",
    "settings.companyViewSource": "View source",
    "settings.companySave": "Save company context",
    "settings.companySaved": "Saved",
    "settings.companyRefreshUnreadable": "We lost track of this website read. Start the refresh again.",
    "settings.companyRefreshStale": "The website proposal changed. Review the refreshed comparison before applying it.",
    "settings.companyRefreshReview": "Website comparison",
    "settings.companyRefreshReady": "Review what changed",
    "settings.companyRefreshReading": "Reading and grounding your site\u2026",
    "settings.companyCoverage": "page coverage",
    "settings.companyResolveAll": "Choose an outcome for every human-held conflict.",
    "settings.companyApplyRefresh": "Apply selected changes",
    "settings.companySelectChange": "Select the {field} change",
    "settings.companyCurrent": "Current confirmed value",
    "settings.companyWebsiteProposal": "Website proposal",
    "settings.companyClass.new": "New",
    "settings.companyClass.machine_change": "Website changed",
    "settings.companyClass.human_conflict": "Needs your decision",
    "settings.companyClass.unchanged": "Unchanged",
    "settings.companyResolution.keep_current": "Keep current",
    "settings.companyResolution.accept_proposal": "Accept website",
    "settings.companyResolution.use_value": "Use my edited value",
    "settings.companyManualKicker": "Private, manual setup",
    "settings.companyManualTitle": "Tell Margince the essentials",
    "settings.companyManualSub": "Website reading is not enabled for this rollout. These three answers are enough to create useful company context, with no model call and no external request.",
    "settings.companyCreateWorkspace": "Create company context",
    "product.title": "Products",
    "product.settingsSub": "Rate-card entries that offer lines snapshot from.",
    "product.open": "Open products",
    "product.new": "New product",
    "product.edit": "Edit product",
    "product.archive": "Archive product",
    "product.archiveConfirm": "Archive this product? Existing offer lines keep their snapshot.",
    "product.name": "Name",
    "product.sku": "SKU",
    "product.description": "Description",
    "product.unit": "Unit",
    "product.unitPrice": "Unit price",
    "product.currency": "Currency",
    "product.taxRate": "Default tax rate %",
    "product.active": "Active",
    "product.activeFilter": "Active only",
    "product.activeFilterAll": "All",
    "product.inactive": "Inactive",
    "product.archived": "Archived",
    "product.sortName": "Name",
    "product.sortCreated": "Newest",
    "product.empty": "No products yet.",
    "template.title": "Offer templates",
    "template.settingsSub": "Branded DE/EN PDF layouts for offers.",
    "template.open": "Open offer templates",
    "template.new": "New template",
    "template.edit": "Edit template",
    "template.archive": "Archive template",
    "template.archiveConfirm": "Archive this template? Offers that reference it fall back to the locale default.",
    "template.name": "Name",
    "template.locale": "Locale",
    "template.isDefault": "Default for locale",
    "template.header": "Header text",
    "template.footer": "Footer text",
    "template.localeFilter": "Locale",
    "template.localeFilterAll": "All locales",
    "template.localeDE": "German (DE)",
    "template.localeEN": "English (US)",
    "template.sortName": "Name",
    "template.empty": "No offer templates yet.",
    "tools.title": "Agent tools",
    "tools.sub": "The governed surface a passport can call \u2014 same inventory an MCP client sees.",
    "tools.col.tool": "Tool",
    "tools.col.verb": "Verb",
    "tools.col.scope": "Scope",
    "tools.col.tier": "Tier",
    "tools.col.egress": "Egress",
    "tools.egress": "reaches out",
    "tools.scopeAll": "All passports",
    "tools.scopedTo": "Reachable by {label}",
    "tools.unreachable": "scope not granted",
    "aiusage.title": "AI usage & budget",
    "aiusage.sub": "Your own bill, made visible \u2014 per task and tier, token-denominated.",
    "aiusage.budget": "{spent} of {budget} tokens \xB7 {pct}%",
    "aiusage.budgetMeter": "Monthly token budget used",
    "aiusage.band.normal": "normal",
    "aiusage.band.degraded": "economy mode",
    "aiusage.band.queued": "budget reached \u2014 background AI queued",
    "aiusage.band.unknown": "unknown budget state",
    "aiusage.col.task": "Task",
    "aiusage.col.tier": "Tier",
    "aiusage.col.calls": "Calls",
    "aiusage.col.cached": "Cached",
    "aiusage.col.tokensIn": "Tokens in",
    "aiusage.col.tokensOut": "Tokens out",
    "aiusage.col.cost": "Est. cost",
    "aiusage.costNote": "Costs are estimates at configured rates.",
    "aiusage.days.show": "Show days",
    "aiusage.days.hide": "Hide days",
    "aiusage.empty": "No AI calls in this window.",
    "aiusage.prevMonth": "Previous month",
    "aiusage.nextMonth": "Next month",
    "aibanner.degraded": "AI running in economy mode.",
    "aibanner.queued": "AI budget reached \u2014 background AI is queued.",
    "aibanner.unknown": "AI budget status is not recognized.",
    "aibanner.link": "View usage",
    "aibanner.dismiss": "Dismiss",
    "aicalls.title": "AI call trace",
    "aicalls.sub": "Every model call \u2014 routing identity, tokens, retries, captured payload.",
    "aicalls.col.when": "When",
    "aicalls.col.task": "Task",
    "aicalls.col.model": "Model",
    "aicalls.col.tokens": "Tokens",
    "aicalls.col.latency": "Latency",
    "aicalls.ms": "{value} ms",
    "aicalls.badge.cacheHit": "cache hit",
    "aicalls.badge.degraded": "degraded",
    "aicalls.badge.retries": "retry \xD7{count}",
    "aicalls.filter.all": "All tasks",
    "aicalls.loadMore": "Load more",
    "aicalls.empty": "No AI calls recorded yet.",
    "aicalls.detail.identity": "Served {served} via {provider} (configured: {configured})",
    "aicalls.detail.source": "Served identity source: {source}",
    "aicalls.detail.context": "Injected context: {scopes}",
    "aicalls.detail.contextNone": "No company context injected",
    "aicalls.detail.attempts": "Attempts",
    "aicalls.detail.request": "Request payload",
    "aicalls.detail.response": "Response payload",
    "aicalls.payload.off": "Payload capture is off \u2014 set ai.capture_payloads: true in margince.yaml to record request/response content.",
    "aicalls.payload.none": "No payload captured for this call.",
    "aiexport.button": "Export as cert scenario",
    "aiexport.title": "Export run as certification scenario",
    "aiexport.nameLabel": "Scenario name",
    "aiexport.checklist": "Secrets were stripped at capture. Personal data was NOT \u2014 review and remove PII, then replace sanitized_by before committing this file to the corpus.",
    "aiexport.copy": "Copy YAML",
    "aiexport.copied": "Copied",
    "aiexport.download": "Download .yaml",
    "aiexport.copyFailed": "Copy failed \u2014 use the preview or download instead.",
    "aiexport.close": "Close",
    "aiexport.previewLabel": "Scenario preview",
    "aiexport.responseLabel": "Model response",
    "countdown.minutesSeconds": "{minutes}m {seconds}s",
    "countdown.expired": "Expired",
    // Quotas & attainment (RD-T06): human-set revenue targets with
    // server-computed attainment, surfaced under the Reports "Quotas" segment.
    "quotas.tab": "Quotas",
    "quotas.sub": "revenue targets \u2014 human-set, attainment computed",
    "quotas.role.owner": "Individual quota",
    "quotas.role.team": "Team quota",
    "quotas.periodRange": "{start} \u2013 {end}",
    "quotas.empty.title": "No quota set",
    "quotas.empty.body": "A quota is a target a human sets \u2014 owner or team, period, amount. We don't guess one for you. Set a target to start tracking attainment from closed-won deals.",
    "quotas.empty.cta": "Set a target",
    "quotas.attained": "attained",
    "quotas.closedWon": "Closed-won this period",
    "quotas.target": "Target",
    "quotas.gap": "Gap to target",
    "quotas.baseCurrencyNote": "Figures in the workspace base currency ({currency}).",
    "quotas.pace.ahead": "Ahead of pace \u2014 {pct}% attained vs {pace}% of period elapsed.",
    "quotas.pace.behind": "Behind pace \u2014 {pct}% attained vs {pace}% of period elapsed.",
    "quotas.pace.met": "Target met \u2014 {pct}% attained.",
    "quotas.computed": "computed server-side",
    "quotas.contributing.title": "What counts toward attainment",
    "quotas.contributing.subtitle": "closed-won deals \xB7 base value in the period",
    "quotas.contributing.deal": "Deal",
    "quotas.contributing.amount": "Counted amount",
    "quotas.contributing.total": "Counted total",
    "quotas.contributing.caption": "Base currency \xB7 open / lost / omitted deals excluded",
    "quotas.explain.formula": "attainment = \u03A3(closed-won base value) \xF7 target, to the cent",
    "quotas.explain.closedWon": "closed-won = {sum} ({count} deals in the period)",
    "quotas.explain.target": "target = {target} (human-set)",
    "quotas.explain.result": "attainment = {sum} \xF7 {target} = {pct}%",
    "quotas.explain.exclusions": "open / lost / omitted deals are excluded; clean-core only",
    "quotas.scopeNote.title": "What this quota deliberately is",
    "quotas.scopeNote.flag": "flagged, not hidden",
    "quotas.scopeNote.body": "The target is human-set \u2014 the AI never invents a quota number. Attainment is computed from closed-won base value and is fully auditable. There is no AI-set goal, no forecast-to-quota auto-fill, and no comp/commission engine yet.",
    "quotas.target.title": "Period target",
    "quotas.target.new": "Set a target",
    "quotas.target.edit": "Edit target",
    "quotas.target.save": "Save target",
    "quotas.target.note": "Editing writes a human-typed value and logs the change. Attainment recomputes against it.",
    "quotas.target.sideFixed": "A quota's owner/team side is fixed \u2014 switch it by archiving and recreating.",
    "quotas.side.label": "Assigned to",
    "quotas.side.owner": "Owner",
    "quotas.side.team": "Team",
    "quotas.owner": "Owner",
    "quotas.team": "Team",
    "quotas.pickOwner": "Select an owner\u2026",
    "quotas.pickTeam": "Select a team\u2026",
    "quotas.amountHint": "Whole euros \u2014 no decimals",
    "quotas.periodStart": "Period start",
    "quotas.periodEnd": "Period end",
    "quotas.amount": "Target amount",
    "quotas.currency": "Currency",
    "quotas.err.targetZero": "This quota has no target yet",
    "quotas.err.computeFailed": "Attainment couldn't be computed",
    "quotas.err.ownerXorTeam": "Choose exactly one of owner or team.",
    "quotas.archive.title": "Archive quota",
    "quotas.archive.confirm": "Archiving drops this quota from the list and stops tracking its attainment. Archived quotas can't be edited.",
    "settings.tab.installation": "Installation",
    "settings.tab.capture": "Capture",
    "installationSettings.orgTitle": "Organization",
    "installationSettings.orgSub": "What this installation is called, and the zone every reporting period is computed in.",
    "installationSettings.currencyTitle": "Currency",
    "installationSettings.currencySub": "The one currency every roll-up converts amounts to.",
    "installationSettings.name": "Organization name",
    "installationSettings.nameHint": "Shown wherever the product names your organization.",
    "installationSettings.timezone": "Reporting timezone",
    "installationSettings.timezoneHint": "IANA zone name (for example Europe/Berlin). Period boundaries in every report are computed in it, separate from your own display timezone.",
    "installationSettings.baseCurrency": "Base currency",
    "installationSettings.baseCurrencyHint": "ISO-4217 code every amount converts to for roll-ups. Changeable until the first deal converts against it.",
    "installationSettings.baseCurrencyLocked": "Locked: deals have already converted against this currency, so changing it would re-mean every roll-up built on them.",
    "installationSettings.save": "Save",
    "captureSettings.title": "Capture",
    "captureSettings.sub": "How captured companies and contacts are enriched after they are created.",
    "captureSettings.autoEnrich.label": "Auto-enrich captured companies",
    "captureSettings.autoEnrich.help": "When on, each new company created from captured mail gets an automatic web dossier \u2014 its site is read and its profile filled in. Runs under a daily limit.",
    "captureSettings.adminOnly": "Only an admin or ops can change this.",
    "ownDomains.companyTitle": "Company domains",
    "ownDomains.title": "Own email domains",
    "ownDomains.sub": "The domains that belong to this company. When colleagues write to each other, that message is not stored. Not even for you.",
    "ownDomains.irreversible": "Adding a domain takes effect from the next message. Removing it later resumes capture from that point on. Mail skipped while it was registered is never offered again by any mailbox. Mail already captured stays.",
    "ownDomains.fromCompany": "From the company profile. Change them there:",
    "ownDomains.empty": "No further domains registered. Add one if your company also writes from another domain.",
    "ownDomains.confirmed": "confirmed",
    "ownDomains.candidate": "seen on a connected mailbox, not confirmed yet",
    "ownDomains.add": "Add",
    "ownDomains.addLabel": "Add an own domain",
    "ownDomains.placeholder": "example.com",
    "ownDomains.remove": "Remove {domain}",
    "webhooks.title": "Webhooks",
    "webhooks.sub": "Outbound subscriptions that receive signed HTTP POSTs for chosen events.",
    "webhooks.new": "New subscription",
    "webhooks.notConfigured": "Outbound webhooks are not enabled on this deployment \u2014 a signing key must be configured first.",
    "webhooks.state.active": "Active",
    "webhooks.state.paused": "Paused",
    "webhooks.updated": "Updated {date}",
    "webhooks.field.targetUrl": "Target URL",
    "webhooks.field.eventTypes": "Event types",
    "webhooks.field.state": "State",
    "webhooks.edit": "Edit",
    "webhooks.archive": "Archive",
    "webhooks.archiveConfirm": "Archiving stops all delivery for this subscription. This can't be undone.",
    "webhooks.rotate": "Rotate secret",
    "webhooks.rotateConfirm.title": "Rotate signing secret?",
    "webhooks.rotateConfirm.body": "Confirming invalidates the current secret immediately and then reveals the new secret once. Copy it and update your receiver as soon as rotation completes.",
    "webhooks.secret.title": "Signing secret",
    "webhooks.secret.warning": "This secret is shown once and can't be retrieved again. Store it now \u2014 deliveries are signed with it.",
    "webhooks.secret.copy": "Copy",
    "webhooks.secret.copied": "Copied",
    "webhooks.secret.copyFailed": "Couldn't copy automatically \u2014 select and copy the secret manually.",
    "webhooks.secret.done": "Done",
    "webhooks.deliveries.show": "View deliveries",
    "webhooks.deliveries.hide": "Hide deliveries",
    "webhooks.deliveries.empty": "No delivery attempts yet.",
    "webhooks.deliveries.deadLetterGroup": "Dead-lettered ({count})",
    "webhooks.deliveries.allGroup": "Other attempts",
    "webhooks.deliveries.column.status": "Status",
    "webhooks.deliveries.column.event": "Event",
    "webhooks.deliveries.column.attempts": "Attempts",
    "webhooks.deliveries.column.lastStatusCode": "Last status",
    "webhooks.deliveries.column.lastError": "Last error",
    "webhooks.deliveries.column.created": "Created",
    "webhooks.deliveries.column.resolved": "Resolved / next retry",
    "webhooks.deliveries.status.pending": "Pending",
    "webhooks.deliveries.status.delivered": "Delivered",
    "webhooks.deliveries.status.retrying": "Retrying",
    "webhooks.deliveries.status.dead_lettered": "Dead-lettered",
    "webhooks.deliveries.replay": "Replay",
    "webhooks.deliveries.replayConfirm.title": "Replay this delivery?",
    "webhooks.deliveries.replayConfirm.body": "Re-attempts delivery now, signed with the current secret and a fresh timestamp. It doesn't wait for the next scheduled retry.",
    "reindexbanner.needed": "Reindex needed",
    "reindexbanner.link": "Review in settings",
    "embedreindex.title": "Search index",
    "embedreindex.sub": "The embedding store's reindex status \u2014 admin/ops only, including viewing it.",
    "embedreindex.loading": "Checking index status\u2026",
    "embedreindex.statusUnavailable": "Index status is not available right now.",
    "embedreindex.statusIdle": "Up to date",
    "embedreindex.statusNeeded": "Reindex needed",
    "embedreindex.statusReembedding": "Reindexing\u2026",
    "embedreindex.lastProgress": "Last progress {duration} ago",
    "embedreindex.entitiesPending": "{count} entities pending",
    "embedreindex.workspacePending": "{count} pending",
    "embedreindex.reviewCta": "Review & reindex",
    "embedreindex.rebuildCta": "Rebuild index",
    "embedreindex.confirmTitle": "Start the reindex",
    "embedreindex.rebuildTitle": "Rebuild the search index",
    "embedreindex.confirmCta": "Start reindex",
    "embedreindex.rebuildConfirmCta": "Rebuild now",
    "embedreindex.starting": "Starting\u2026",
    "embedreindex.previewLoading": "Estimating scope\u2026",
    "embedreindex.estimateEntities": "Entities to (re)embed:",
    "embedreindex.estimateTokens": "Estimated AI tokens:",
    "embedreindex.estimateCost": "Estimated cost:",
    "embedreindex.estimateQualityHeuristic": "Heuristic estimate \u2014 a cold work-shape floor, not observed spend.",
    "embedreindex.utilizationTitle": "Budget impact",
    "embedreindex.impact.normal": "normal",
    "embedreindex.impact.degraded": "would enter economy mode",
    "embedreindex.impact.queued": "would be queued",
    "consent.title": "Authorize access",
    "consent.asks": "{client} wants to act in Margince as you.",
    "consent.redirectsTo": "Margince will send the authorization back to {host}.",
    "consent.redirectsToLoopback": "That is an address on this computer, and this connection cannot prove which program is listening on it.",
    "consent.lend": "Lend it one of your agent passports",
    "consent.grantedNote": "This connection gets exactly the scopes shown \u2014 the ones this passport carries.",
    "consent.offline": "It will stay connected without asking again, renewing access until you revoke it.",
    "consent.approve": "Authorize",
    "consent.deny": "Deny access",
    "consent.emptyTitle": "You need an agent passport first",
    "consent.emptyBody": "A passport is the authority you lend an agent \u2014 it never exceeds your own permissions, and you can revoke it at any time. Mint one and we'll bring you back here to finish connecting {client}.",
    "consent.emptyCta": "Mint a passport",
    "consent.expires": "expires {date}",
    "consent.resumeTitle": "Finish connecting {client}",
    "consent.resumeBody": "You came here to mint a passport for {client}. Once you have one, pick up where you left off.",
    "consent.resume": "Continue connecting",
    "consent.resumeDismiss": "Cancel this connection",
    "consent.reentering": "Reconnecting\u2026",
    "consent.backToApp": "Back to Margince",
    "consent.staleTitle": "This request has expired",
    // No {client}: this card renders without the consent-request fetch, so the
    // client's name is not available to name here.
    "consent.staleBody": "The connection request is no longer valid. Go back to the app you were connecting and start again \u2014 reloading this page will not help.",
    "consent.unlendableTitle": "That passport can no longer be lent",
    "consent.unlendableBody": "The passport you chose for {client} was revoked, expired, or is already bound to another connection. Choose a different one below.",
    "consent.invalidTitle": "This connection request could not be completed",
    "consent.invalidBody": "This installation will not authorize the request as it stands \u2014 the app may no longer be registered here. Go back to the app you were connecting and start again.",
    "consent.unnamedPassport": "Unnamed passport ({id})",
    "person.thin.title": "What we know so far",
    "person.thin.known": "We have {what} for {name}, but nobody here has a recorded exchange with them yet.",
    "person.thin.remediation.capture": "Connect the mailbox that writes to them, and this page fills itself in \u2014 every field with the source it came from.",
    "person.thin.remediation.employer": "Add their employer and Margince can read that company's site for their role.",
    "person.thin.logFirst": "Log the first interaction",
    "person.timeline.all": "All",
    "person.timeline.messages": "Messages",
    "person.timeline.meetings": "Meetings",
    "person.timeline.tasks": "Tasks",
    "person.enriched.title": "What Margince read",
    "person.enriched.sub": "Each value with the text it was read from. Correct one and the correction stands.",
    "person.enriched.field.title": "Title",
    "person.enriched.field.phone": "Phone",
    "person.enriched.field.role": "Role",
    "person.enriched.field.linkedin": "LinkedIn",
    "person.enriched.field.org_name": "Company",
    "person.enriched.readFrom": "Read from {source} on {when}",
    "person.enriched.correctedByYou": "Corrected by you",
    "person.enriched.confirmed": "Confirmed",
    "person.enriched.correct": "Correct",
    "person.enriched.confirm": "That is right",
    "person.enriched.save": "Save the correction",
    "person.enriched.cancel": "Cancel",
    "person.graph.loading": "Reading the network around this contact\u2026",
    "person.graph.routeTitle": "The warmest way in",
    "person.graph.routeDirect": "{name} already corresponds with them.",
    "person.graph.routeVia": "{name} corresponds with {through} at the same company.",
    "person.graph.noRoute": "Nobody here corresponds with them or with anyone at their company yet.",
    "person.graph.direct": "Who knows them",
    "person.graph.directSub": "Colleagues who have corresponded with this contact themselves.",
    "person.graph.noDirect": "Nobody here has corresponded with them.",
    "person.graph.account": "At the same company",
    "person.graph.accountSub": "Their colleagues, and who here is warmest with each.",
    "person.graph.noAccount": "No other contacts on record at their company.",
    "person.graph.omitted": "Part of this is hidden because you do not have the grant for it.",
    "person.graph.noEdge": "No recorded correspondence with {name}.",
    "person.graph.withColleague": "with {name}",
    "person.graph.withContact": "with this contact",
    "person.graph.counts": "{total} interactions in 90 days \xB7 {inbound} in, {outbound} out",
    "person.graph.countsOnly": "Counts only \u2014 the messages themselves stay on the timeline.",
    "person.graph.untitledMessage": "Message with no subject",
    "person.graph.dropped": "{count} more not shown.",
    "person.moment.dismiss": "Not now",
    "person.moment.recommended": "Next:",
    "person.moment.willConfirm": "will ask you to confirm",
    "person.moment.blocked": "Not available on this record.",
    "person.moment.kind.replied_after_gap": "They came back",
    "person.moment.kind.unanswered_inbound": "You owe a reply",
    "person.moment.kind.meeting_ahead": "Coming up",
    "person.moment.kind.task_overdue": "Overdue",
    "person.moment.kind.went_quiet": "Gone quiet",
    "person.change.repliedAfterGap": "They replied after {days} quiet days.",
    "person.change.wentQuiet": "Nothing has happened for {days} days.",
    "person.change.warmed": "The relationship moved from {from} to {to}.",
    "person.change.cooled": "The relationship fell from {from} to {to}.",
    "person.band.none": "no contact",
    "person.band.weak": "weak",
    "person.band.moderate": "moderate",
    "person.band.strong": "strong",
    "person.pulse.title": "Relationship",
    "person.pulse.warmestIs": "{name} has the warmest relationship here.",
    "person.pulse.nobodyYet": "Nobody here has a recorded exchange with them yet.",
    "person.pulse.lastInbound": "They last wrote",
    "person.pulse.lastOutbound": "We last wrote",
    "person.pulse.neverInbound": "never",
    "person.pulse.neverOutbound": "never",
    "person.pulse.why": "How this is computed",
    "person.pulse.arithmetic": "Score {score}/100 = 100 x recency {recency} x frequency {frequency} x reciprocity {reciprocity}. Computed at read from captured cadence, never stored.",
    "person.identity.title": "Identity",
    "person.identity.email": "Email",
    "person.identity.phone": "Phone",
    "person.identity.currentRole": "Current role",
    "person.identity.buyingRole": "Buying role",
    "person.career.title": "Former roles",
    "person.consent.title": "Outbound guard",
    "person.consent.allowed": "Allowed: {purposes}",
    "person.consent.noneGranted": "No purpose is granted, so outbound stays blocked.",
    "person.consent.blocked": "Blocked: {purposes}",
    "person.network.title": "Who here knows them",
    "person.network.twoWay": "{count} two-way exchanges in 90 days",
    "person.network.oneSided": "{count} interactions in 90 days, one-sided",
    "person.network.replied": "replied {when}",
    // The person record page V2 (ADR-0096). The strip, rail and card words are
    // split by SLOT rather than by sentence, because the same word means
    // different things in different slots: "Never" under a direction is an
    // absence of correspondence, "None" under a meeting is an absence of a
    // booking, and German renders them differently.
    "person.page.loading": "Loading\u2026",
    "person.page.notOpened": "This contact could not be opened.",
    "person.page.asideLabel": "Relationship context",
    "person.page.buyingRole": "Buying role",
    "person.page.owner": "Owner",
    "person.page.ownerAssigned": "Assigned",
    "person.page.ownerUnassigned": "Unassigned",
    "person.page.linkedin": "LinkedIn",
    "person.page.tabPlaceholder": "This tab is not built yet. The overview carries the relationship; this will carry {topic}.",
    "person.tab.overview": "Overview",
    "person.tab.activity": "Activity",
    "person.tab.deals": "Deals",
    "person.tab.meetings": "Meetings",
    "person.tab.research": "Research",
    "person.tab.files": "Files",
    "person.tab.history": "History",
    "person.topic.overview": "overview",
    "person.topic.activity": "activity",
    "person.topic.deals": "deals",
    "person.topic.meetings": "meetings",
    "person.topic.research": "research",
    "person.topic.files": "files",
    "person.topic.history": "history",
    "person.action.email": "Email",
    "person.action.call": "Call",
    "person.action.book": "Book",
    "person.action.addTask": "Add task",
    "person.action.research": "Research",
    "person.action.more": "More actions",
    "person.strip.lastInbound": "Last inbound",
    "person.strip.lastOutbound": "Last outbound",
    "person.strip.reciprocity": "Reciprocity",
    "person.strip.openDeal": "Open deal",
    "person.strip.nextMeeting": "Next meeting",
    "person.strip.consent": "Consent",
    "person.strip.notShown": "Not shown",
    "person.strip.never": "Never",
    "person.strip.today": "Today",
    "person.strip.yesterday": "Yesterday",
    "person.strip.days": "{count} days",
    "person.strip.inOut": "{inbound} in \xB7 {outbound} out",
    "person.strip.noOpenDeal": "No open deal",
    "person.strip.noMeeting": "None",
    "person.consent.allowedWord": "Allowed",
    "person.consent.blockedWord": "Blocked",
    "person.consent.unknownWord": "Unknown",
    "person.today.heading": "Today with {name}",
    "person.today.source": "{count} source",
    "person.today.sources": "{count} sources",
    "person.today.updated": "Updated {when}",
    "person.today.freshToday": "today",
    "person.today.freshYesterday": "yesterday",
    "person.today.freshDaysAgo": "{count} days ago",
    "person.brief.title": "Relationship brief",
    "person.brief.reading": "Reading the relationship\u2026",
    "person.brief.empty": "Nothing has been captured yet that this brief could be written from.",
    "person.brief.sourceEmail": "Email thread",
    "person.brief.sourceDeal": "Deal notes",
    "person.matters.title": "What matters to {name}",
    "person.matters.priorities": "Priorities",
    "person.matters.objections": "Objections",
    "person.matters.successCriteria": "Success criteria",
    "person.matters.absent": "Nothing captured yet",
    "person.commercial.title": "Open deal & buying role",
    "person.commercial.withheld": "You do not have access to this person's deals.",
    "person.commercial.noDeal": "No open deal.",
    "person.commercial.closes": "closes {date}",
    "person.commercial.committee": "Buying committee",
    "person.commercial.openDeal": "Open deal",
    "person.loops.title": "Commitments & open loops",
    "person.loops.empty": "Nothing has been promised or asked in the captured conversations.",
    "person.loops.ours": "You",
    "person.loops.question": "Open question",
    "person.loops.overdue": "overdue {count} days",
    "person.loops.due": "due {when}",
    "person.loops.dueToday": "today",
    "person.loops.dueTomorrow": "tomorrow",
    "person.loops.dueInDays": "in {count} days",
    "person.loops.waiting": "waiting",
    "person.loops.open": "open",
    "person.memory.title": "Conversation memory",
    "person.memory.empty": "Nothing captured on this channel yet.",
    "person.memory.all": "All",
    "person.memory.email": "Email",
    "person.memory.meetings": "Meetings",
    "person.memory.calls": "Calls",
    "person.memory.notes": "Notes",
    "person.memory.channelEmail": "Email",
    "person.memory.channelMeeting": "Meeting",
    "person.memory.channelCall": "Call",
    "person.memory.channelNote": "Note",
    "person.memory.replied": "Replied",
    "person.memory.unanswered": "Unanswered",
    "person.rail.nextActions": "Next best actions",
    "person.rail.reviewFirst": "Review first",
    "person.rail.blocked": "Blocked",
    "person.rail.ready": "Ready",
    "person.rail.pulseTitle": "Relationship pulse",
    "person.rail.explain": "Explain",
    "person.rail.direction": "Direction",
    "person.rail.twoWay": "Two-way",
    "person.rail.oneSided": "One-sided",
    "person.rail.lastReply": "Last reply",
    "person.rail.coverage": "Coverage",
    "person.rail.colleagueOne": "1 colleague",
    "person.rail.colleagues": "{count} colleagues",
    "person.rail.trend": "Trend",
    "person.rail.noInbound": "No inbound",
    "person.rail.cooling": "Cooling",
    "person.rail.warming": "Warming",
    "person.rail.overall": "Overall",
    "person.rail.thin": "Thin",
    "person.rail.atRisk": "At risk",
    "person.rail.strong": "Strong",
    "person.rail.whoKnows": "Who knows {name}",
    "person.rail.nobodyYet": "Nobody here has corresponded with them yet.",
    "person.rail.exchanges": "{count} exchanges",
    "person.rail.signals": "Signals & risks",
    "person.rail.noSignals": "Nothing stands out on this relationship.",
    "person.rail.noReplyDays": "No reply for {count} days",
    "person.rail.repliedDaysAgo": "Replied {count} days ago",
    "person.rail.singleThreaded": "Single-threaded on this deal",
    "person.rail.noMeetingBooked": "No next meeting booked",
    "person.rail.consentTitle": "Consent & channels",
    "person.rail.email": "Email",
    "person.rail.phone": "Phone",
    "person.rail.recentActivity": "Recent activity",
    "person.rail.nothingCaptured": "Nothing captured yet.",
    "person.rail.viewAllActivity": "View all activity",
    "person.drawer.close": "Close",
    "person.composer.title": "Draft follow-up \xB7 {name}",
    "person.composer.to": "To",
    "person.composer.subject": "Subject",
    "person.composer.body": "Message",
    "person.composer.drafting": "Writing a draft\u2026",
    "person.composer.why": "Why this draft",
    "person.composer.consentUnknown": "No consent decision is recorded for this channel.",
    "person.composer.confirmFirst": "Sending is confirm-first. This draft is not sent until you approve.",
    "person.composer.reviewSend": "Review & send",
    "person.composer.staged": "Staged for approval",
    "person.composer.aiDisclosure": "AI-assisted draft \xB7 review every word",
    "person.research.title": "Deep research \xB7 {name}",
    "person.research.publicOnly": "Public sources only",
    "person.research.running": "Reading public sources\u2026",
    "person.research.notConnected": "No data provider yet connected. Margince never researches a person on its own authority \u2014 a licensed provider carries the lawful basis this needs.",
    "person.research.staged": "Research is staged. Nothing changes {name}'s record until you review and save.",
    "person.research.stats": "{sources} sources read \xB7 {claims} cited claims",
    "person.research.dismiss": "Dismiss",
    "person.research.discard": "Discard",
    "person.research.save": "Review & save {count} claims",
    "person.research.evidenceOrOmit": "AI-assisted \xB7 evidence-or-omit \xB7 public information only",
    "person.meeting.title": "Meeting brief",
    "person.meeting.loading": "Assembling the brief\u2026",
    "person.meeting.assembledNow": "Assembled just now, from the latest data",
    "person.meeting.header": "At a glance",
    "person.meeting.goal": "Goal for this meeting",
    "person.meeting.attendees": "Attendees",
    "person.meeting.commitments": "Open commitments",
    "person.meeting.deal_state": "Where the deal stands",
    "person.meeting.risks": "Risks and watch-outs",
    "person.meeting.talking_points": "Suggested talking points",
    "person.meeting.company_context": "Company context",
    "co.strip.healthSummary": "Health",
    "co.strip.healthSummary.failingOf": "{failing} of {rated} at risk",
    "co.strip.healthSummary.of": "{rated} of 3 rated",
    "today.source.suggestions": "the advice"
  };

  // frontend/src/i18n/vi.ts
  init_define_import_meta_env();
  var vi = {
    "app.title": "Design token Margince",
    "app.subtitle": "Ledger Green (ADR-0040) \u2014 gi\xE1 tr\u1ECB chu\u1EA9n kh\u1EDBp v\u1EDBi b\u1EA3n mockup trong spec; test ghim ch\xFAng l\u1EA1i.",
    "theme.toDark": "Giao di\u1EC7n t\u1ED1i",
    "theme.toLight": "Giao di\u1EC7n s\xE1ng",
    // Hai giao diện là hai lựa chọn của một nhóm — Cài đặt → Tài khoản hiện cả hai
    // cùng lúc, nên mỗi nhãn nói nó LÀ gì chứ không nói cú nhấp làm gì. Hai nhãn
    // phía trên là tên của nút chỉ có biểu tượng trên trang đăng nhập và onboarding.
    "theme.light": "S\xE1ng",
    "theme.dark": "T\u1ED1i",
    "section.surfaces": "B\u1EC1 m\u1EB7t",
    "section.accentAi": "M\xE0u nh\u1EA5n & AI",
    "section.text": "Ch\u1EEF",
    "section.status": "Tr\u1EA1ng th\xE1i",
    "section.typeRamp": "Thang ch\u1EEF",
    "section.trust": "Th\xE0nh ph\u1EA7n tin c\u1EADy (B-EP09.3a)",
    "type.display": "Ch\u1EEF ti\xEAu \u0111\u1EC1 \u2014 Outfit 600",
    "type.body": "Ch\u1EEF n\u1ED9i dung \u2014 DM Sans 400, ki\u1EC3u ch\u1EEF \u0111\u1ECDc m\u1EB7c \u0111\u1ECBnh.",
    "type.mono": "Ch\u1EEF \u0111\u01A1n c\xE1ch \u2014 JetBrains Mono, tr\xEDch \u0111o\u1EA1n b\u1EB1ng ch\u1EE9ng v\xE0 ID.",
    "trust.accept": "Ch\u1EA5p nh\u1EADn",
    "trust.edit": "S\u1EEDa",
    "trust.dismiss": "B\u1ECF qua",
    "trust.save": "L\u01B0u",
    "trust.typedByYou": "do b\u1EA1n nh\u1EADp",
    "trust.typedByHuman": "do ng\u01B0\u1EDDi nh\u1EADp",
    "trust.typedByPrefix": "nh\u1EADp b\u1EDFi",
    "trust.sourceUnknown": "kh\xF4ng ghi nh\u1EADn ngu\u1ED3n",
    "trust.agentTag": "agent: {agent}",
    "trust.connectorTag": "qua {connector}",
    "trust.dismissed": "\u0110\xE3 b\u1ECF qua \u0111\u1EC1 xu\u1EA5t.",
    "trust.stagedProposal": "\u0111\u1EC1 xu\u1EA5t ch\u1EDD duy\u1EC7t",
    "trust.resolvedValue": "gi\xE1 tr\u1ECB \u0111\xE3 ch\u1ED1t",
    "trust.editValue": "S\u1EEDa {description}",
    "trust.evidenceFrom": "B\u1EB1ng ch\u1EE9ng t\u1EEB {source}",
    "history.created": "\u2014 \u0111\xE3 t\u1EA1o \u2014",
    "history.oldValue": "Gi\xE1 tr\u1ECB tr\u01B0\u1EDBc",
    "history.newValue": "Gi\xE1 tr\u1ECB m\u1EDBi",
    "history.cleared": "\u2014 \u0111\xE3 xo\xE1 \u2014",
    "history.passport": "Passport agent",
    "history.empty": "Ch\u01B0a ghi nh\u1EADn thay \u0111\u1ED5i n\xE0o",
    "history.onBehalfOf": "thay m\u1EB7t {name}",
    "history.fieldEmpty": "\u0110\u01B0\u1EE3c \u0111\u1EB7t khi t\u1EA1o v\xE0 ch\u01B0a t\u1EEBng \u0111\u1ED5i \u2014 nh\u1EADt k\xFD ki\u1EC3m to\xE1n kh\xF4ng ghi nh\u1EADn ch\u1EC9nh s\u1EEDa n\xE0o. L\u1ECBch s\u1EED tr\u1ED1ng l\xE0 trung th\u1EF1c, kh\xF4ng ph\u1EA3i thi\u1EBFu s\xF3t.",
    "history.filterEmpty": "Kh\xF4ng c\xF3 thay \u0111\u1ED5i n\xE0o kh\u1EDBp b\u1ED9 l\u1ECDc n\xE0y.",
    "history.clearFilter": "Xo\xE1 b\u1ED9 l\u1ECDc",
    "history.allFields": "T\u1EA5t c\u1EA3 tr\u01B0\u1EDDng",
    "history.actorAll": "T\u1EA5t c\u1EA3",
    "history.actorHuman": "Ng\u01B0\u1EDDi",
    "history.actorAgent": "Agent",
    "history.tabChanges": "Thay \u0111\u1ED5i",
    "history.tabFields": "L\u1ECBch s\u1EED tr\u01B0\u1EDDng",
    "confidence.high": "cao",
    "confidence.med": "trung b\xECnh",
    "confidence.low": "th\u1EA5p",
    "autonomy.auto": "t\u1EF1 \u0111\u1ED9ng th\u1EF1c thi",
    "autonomy.confirm": "x\xE1c nh\u1EADn tr\u01B0\u1EDBc",
    "nav.home": "Trang ch\u1EE7",
    "nav.contacts": "Contact",
    "nav.companies": "C\xF4ng ty",
    "nav.leads": "Lead",
    "nav.deals": "Pipeline",
    "nav.tasks": "C\xF4ng vi\u1EC7c",
    "nav.inbox": "Ph\xEA duy\u1EC7t",
    "nav.reports": "B\xE1o c\xE1o",
    "nav.ai": "H\u1ECFi Margince",
    "nav.settings": "C\xE0i \u0111\u1EB7t",
    "nav.design": "H\u1EC7 th\u1ED1ng thi\u1EBFt k\u1EBF",
    "nav.automations": "T\u1EF1 \u0111\u1ED9ng ho\xE1",
    "nav.group.records": "D\u1EEF li\u1EC7u",
    "nav.group.work": "C\xF4ng vi\u1EC7c",
    "nav.group.intelligence": "Ph\xE2n t\xEDch",
    "nav.dedupe": "Tr\xF9ng l\u1EB7p",
    "nav.products": "S\u1EA3n ph\u1EA9m",
    "nav.offerTemplates": "M\u1EABu b\xE1o gi\xE1",
    "nav.offers": "B\xE1o gi\xE1",
    "nav.share": "Chia s\u1EBB",
    "nav.search": "K\u1EBFt qu\u1EA3 t\xECm ki\u1EBFm",
    "shell.railAria": "\u0110i\u1EC1u h\u01B0\u1EDBng ch\xEDnh",
    "shell.logoAria": "Margince",
    "shell.search": "T\xECm ki\u1EBFm",
    "shell.signOutAria": "\u0110\u0103ng xu\u1EA5t",
    "shell.collapse": "Thu g\u1ECDn thanh b\xEAn",
    "shell.expand": "M\u1EDF r\u1ED9ng thanh b\xEAn",
    "shell.accountAria": "T\xE0i kho\u1EA3n",
    "shell.account": "T\xE0i kho\u1EA3n",
    "shell.theme": "Giao di\u1EC7n",
    "shell.views": "Ch\u1EBF \u0111\u1ED9 xem",
    "shell.more": "Th\xEAm",
    "shell.unknownPage": "Kh\xF4ng t\xECm th\u1EA5y",
    "shell.closeMenu": "\u0110\xF3ng",
    "shell.navBack": "Quay l\u1EA1i",
    "shell.navBackTo": "Quay l\u1EA1i {name}",
    "shell.navTop": "\u0110i\u1EC1u h\u01B0\u1EDBng",
    "shell.sectionSwitch": "{name} \u2014 chuy\u1EC3n m\u1EE5c",
    "agent.title": "Margince AI",
    "agent.regionAria": "Tr\u1EA1ng th\xE1i Margince AI",
    "agent.configured": "\u0110\xE3 c\u1EA5u h\xECnh",
    "agent.exampleActivity": "\u0110ang b\u1ED5 sung th\xF4ng tin cho 4 contact m\u1EDBi",
    "agent.exampleRouting": "C\u1EE5c b\u1ED9 + \u0111\xE1m m\xE2y",
    "agent.exampleCost": "\u20AC2.41",
    "agent.fixture": "D\u1EEF li\u1EC7u v\xED d\u1EE5",
    "agent.approvals": "Ph\xEA duy\u1EC7t \u0111ang ch\u1EDD",
    "agent.toolsTitle": "C\xF4ng c\u1EE5 t\xE1c nh\xE2n",
    "agent.toolsSummary": "{auto} t\u1EF1 \u0111\u1ED9ng \xB7 {confirm} x\xE1c nh\u1EADn",
    "agent.activityLabel": "Ho\u1EA1t \u0111\u1ED9ng",
    "agent.routingLabel": "\u0110\u1ECBnh tuy\u1EBFn",
    "agent.spendLabel": "Chi ti\xEAu h\xF4m nay",
    "locale.name.en": "English",
    "locale.name.de": "Deutsch",
    "locale.name.vi": "Ti\u1EBFng Vi\u1EC7t",
    "locale.switchLabel": "Ng\xF4n ng\u1EEF",
    "screen.pending": "Ch\u01B0a d\u1EF1ng \u2014 m\xE0n h\xECnh n\xE0y s\u1EBD c\xF3 c\xF9ng ticket x\xE2y d\u1EF1ng c\u1EE7a n\xF3.",
    "ext.notFound": "B\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y kh\xF4ng b\u1EADt ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng n\xE0o t\xEAn \u201C{name}\u201D.",
    "ext.operations": "C\xE1c thao t\xE1c \u0111\xE3 c\xF4ng b\u1ED1",
    "search.title": "T\xECm ki\u1EBFm",
    "search.placeholder": "T\xECm ng\u01B0\u1EDDi, c\xF4ng ty, deal, ho\u1EA1t \u0111\u1ED9ng, lead\u2026",
    "search.empty": "Kh\xF4ng c\xF3 k\u1EBFt qu\u1EA3 cho \u201C{q}\u201D.",
    "search.group.person": "Ng\u01B0\u1EDDi",
    "search.group.organization": "T\u1ED5 ch\u1EE9c",
    "search.group.deal": "Deal",
    "search.group.activity": "Ho\u1EA1t \u0111\u1ED9ng",
    "search.group.lead": "Lead",
    "search.why": "V\xEC sao c\xF3 k\u1EBFt qu\u1EA3 n\xE0y",
    "search.relevance": "\u0111\u1ED9 li\xEAn quan {pct}%",
    "search.tier.authoritative": "\u0111\xE3 x\xE1c minh",
    "search.tier.mirrored": "t\u1EEB HubSpot",
    "context.title": "B\u1EB1ng ch\u1EE9ng li\xEAn quan",
    "context.empty": "Ch\u01B0a c\xF3 g\xEC li\xEAn quan.",
    "palette.aria": "B\u1EA3ng l\u1EC7nh",
    "palette.placeholder": "\u0110i t\u1EDBi, ho\u1EB7c h\u1ECFi b\u1EA5t c\u1EE9 \u0111i\u1EC1u g\xEC\u2026",
    "palette.empty": "Kh\xF4ng c\xF3 k\u1EBFt qu\u1EA3.",
    "palette.askAi": "H\u1ECFi AI: \u201C{query}\u201D",
    "palette.typeScreen": "M\xE0n h\xECnh",
    "palette.typeAction": "H\xE0nh \u0111\u1ED9ng",
    "palette.typeRecord": "B\u1EA3n ghi",
    "palette.seeAll": "Xem t\u1EA5t c\u1EA3 k\u1EBFt qu\u1EA3 cho \u201C{query}\u201D",
    "action.newDeal": "Deal m\u1EDBi",
    "action.readCompany": "\u0110\u1ECDc m\u1ED9t c\xF4ng ty",
    "action.booking": "Trang \u0111\u1EB7t l\u1ECBch",
    "fab.open": "H\u1ECFi v\u1EC1 m\u1EE5c n\xE0y",
    "fab.close": "\u0110\xF3ng",
    "fab.panelAria": "H\u1ECFi v\u1EC1 b\u1EA3n ghi n\xE0y",
    "fab.context": "H\u1ECFi v\u1EC1 {context}",
    "fab.scope": "Agent ch\u1EC9 \u0111\u1ECDc \u0111\u01B0\u1EE3c nh\u1EEFng g\xEC b\u1EA1n th\u1EA5y \u0111\u01B0\u1EE3c.",
    "fab.inputAria": "C\xE2u h\u1ECFi c\u1EE7a b\u1EA1n",
    "fab.placeholder": "H\u1ECFi v\u1EC1 nh\u1EEFng g\xEC b\u1EA1n \u0111ang xem\u2026",
    "fab.send": "H\u1ECFi",
    "explain.open": "Gi\u1EA3i th\xEDch con s\u1ED1 n\xE0y",
    "explain.title": "Con s\u1ED1 n\xE0y \u0111\u01B0\u1EE3c d\u1EF1ng th\u1EBF n\xE0o",
    "explain.rate": "t\u1EF7 gi\xE1 {rate} ng\xE0y {date}",
    "brief.nothingSent": "Ch\u01B0a g\u1EEDi g\xEC",
    "board.count": "{count} deal",
    "board.weighted": "tr\u1ECDng s\u1ED1 {value}",
    "deal.stalled": "\u0111\xECnh tr\u1EC7",
    "deal.singleThreaded": "ch\u1EC9 m\u1ED9t \u0111\u1EA7u m\u1ED1i",
    "deal.staged": "ch\u1EDD duy\u1EC7t",
    "deal.archived": "\u0111\xE3 l\u01B0u tr\u1EEF",
    "record.timeline": "Timeline",
    "record.edit": "S\u1EEDa",
    "record.save": "L\u01B0u",
    "record.archive": "L\u01B0u tr\u1EEF",
    "record.disqualify": "Lo\u1EA1i b\u1ECF",
    "record.archiveConfirm": "B\u1EA1n ch\u1EAFc ch\u1EE9? Thao t\xE1c n\xE0y l\u01B0u tr\u1EEF b\u1EA3n ghi \u2014 kh\xF4ng c\xF3 n\xFAt ho\xE0n t\xE1c.",
    "record.disqualifyConfirm": "B\u1EA1n ch\u1EAFc ch\u1EE9? Thao t\xE1c n\xE0y lo\u1EA1i b\u1ECF v\xE0 l\u01B0u tr\u1EEF lead \u2014 kh\xF4ng c\xF3 n\xFAt ho\xE0n t\xE1c.",
    "record.archived": "\u0110\xE3 l\u01B0u tr\u1EEF",
    "record.archivedReadOnly": "C\xF4ng ty n\xE0y \u0111\xE3 l\u01B0u tr\u1EEF. Kh\xF4i ph\u1EE5c \u0111\u1EC3 thay \u0111\u1ED5i b\u1EA5t k\u1EF3 th\xF4ng tin n\xE0o.",
    "record.share": "Chia s\u1EBB",
    "record.moreActions": "Th\xEAm thao t\xE1c",
    "record.fullHistory": "L\u1ECBch s\u1EED \u0111\u1EA7y \u0111\u1EE7",
    "share.title": "Chia s\u1EBB b\u1EA3n ghi n\xE0y",
    "share.ceiling.pre": "Vi\u1EC7c c\u1EA5p quy\u1EC1n thay \u0111\u1ED5i ai xem \u0111\u01B0\u1EE3c ",
    "share.ceiling.recordEmphasis": "\u0111\xFAng m\u1ED9t b\u1EA3n ghi n\xE0y",
    "share.ceiling.mid": " \u2014 kh\xF4ng g\xEC kh\xE1c trong ph\u1EA1m vi c\u1EE7a ng\u01B0\u1EDDi \u0111\xF3 thay \u0111\u1ED5i. M\u1ED9t l\u01B0\u1EE3t chia s\u1EBB b\u1ECB gi\u1EDBi h\u1EA1n b\u1EDFi ch\xEDnh quy\u1EC1n truy c\u1EADp c\u1EE7a b\u1EA1n, ",
    "share.ceiling.noWider": "kh\xF4ng r\u1ED9ng h\u01A1n",
    "share.ceiling.post": ".",
    "share.unknownRecord": "\u0110\xE2y kh\xF4ng ph\u1EA3i b\u1EA3n ghi c\xF3 th\u1EC3 chia s\u1EBB.",
    "share.grantAccess": "C\u1EA5p quy\u1EC1n truy c\u1EADp",
    "share.subject": "Ng\u01B0\u1EDDi ho\u1EB7c nh\xF3m",
    "share.alreadyGranted": "\u0111\xE3 \u0111\u01B0\u1EE3c c\u1EA5p quy\u1EC1n",
    "share.kindPerson": "Ng\u01B0\u1EDDi",
    "share.kindTeam": "Nh\xF3m",
    "share.access": "M\u1EE9c truy c\u1EADp",
    "share.access.read": "\u0110\u1ECDc",
    "share.access.write": "Ghi",
    "share.access.readNote": "M\u1EDF v\xE0 \u0111\u1ECDc \u0111\u01B0\u1EE3c b\u1EA3n ghi n\xE0y \u2014 kh\xF4ng s\u1EEDa hay g\u1EEDi \u0111\u01B0\u1EE3c.",
    "share.access.writeNote": "M\u1EDF, s\u1EEDa v\xE0 b\u1ED5 sung \u0111\u01B0\u1EE3c b\u1EA3n ghi n\xE0y \u2014 kh\xF4ng \u0111\u1ED5i \u0111\u01B0\u1EE3c ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch hay vi\u1EC7c chia s\u1EBB.",
    "share.expiry": "Th\u1EDDi h\u1EA1n",
    "share.expiry.none": "Kh\xF4ng h\u1EBFt h\u1EA1n (\u0111\u1EBFn khi thu h\u1ED3i)",
    "share.expiry.day": "H\u1EBFt h\u1EA1n sau 24 gi\u1EDD",
    "share.expiry.week": "H\u1EBFt h\u1EA1n sau 7 ng\xE0y",
    "share.expiry.month": "H\u1EBFt h\u1EA1n sau 30 ng\xE0y",
    "share.reason": "L\xFD do",
    "share.grant": "C\u1EA5p quy\u1EC1n truy c\u1EADp",
    "share.whoHasAccess": "Ai c\xF3 quy\u1EC1n truy c\u1EADp",
    "share.grantedBy": "c\u1EA5p b\u1EDFi",
    "share.revoke": "Thu h\u1ED3i",
    "share.revokeConfirm": "Thu h\u1ED3i quy\u1EC1n n\xE0y? Ng\u01B0\u1EDDi \u0111\u01B0\u1EE3c c\u1EA5p s\u1EBD m\u1EA5t quy\u1EC1n truy c\u1EADp b\u1EA3n ghi \u1EDF y\xEAu c\u1EA7u k\u1EBF ti\u1EBFp \u2014 kh\xF4ng c\xF3 n\xFAt ho\xE0n t\xE1c.",
    "share.approvalRequired": "L\u01B0\u1EE3t chia s\u1EBB n\xE0y c\u1EA7n \u0111\u01B0\u1EE3c ph\xEA duy\u1EC7t tr\u01B0\u1EDBc khi c\xF3 hi\u1EC7u l\u1EF1c \u2014 n\xF3 \u0111\xE3 \u0111\u01B0\u1EE3c x\u1EBFp v\xE0o h\u1ED9p ph\xEA duy\u1EC7t, ch\u01B0a \xE1p d\u1EE5ng.",
    "share.empty": "Ch\u01B0a c\xF3 quy\u1EC1n n\xE0o \u0111\u01B0\u1EE3c c\u1EA5p th\u1EE7 c\xF4ng tr\xEAn b\u1EA3n ghi n\xE0y.",
    "share.teamMembers.one": "Nh\xF3m \xB7 {count} th\xE0nh vi\xEAn",
    "share.teamMembers.other": "Nh\xF3m \xB7 {count} th\xE0nh vi\xEAn",
    "share.rosterLoading": "\u0110ang t\u1EA3i danh s\xE1ch ng\u01B0\u1EDDi v\xE0 nh\xF3m\u2026",
    "share.rosterErrorUsers": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c danh s\xE1ch ng\u01B0\u1EDDi \u2014 c\xE1c nh\xF3m hi\u1EC3n th\u1ECB b\xEAn d\u01B0\u1EDBi.",
    "share.rosterErrorTeams": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c danh s\xE1ch nh\xF3m \u2014 nh\u1EEFng ng\u01B0\u1EDDi d\xF9ng hi\u1EC3n th\u1ECB b\xEAn d\u01B0\u1EDBi.",
    "share.rosterErrorBoth": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c danh s\xE1ch ng\u01B0\u1EDDi hay nh\xF3m.",
    "share.rosterEmpty": "Kh\xF4ng t\xECm th\u1EA5y ng\u01B0\u1EDDi hay nh\xF3m n\xE0o c\xF3 th\u1EC3 chia s\u1EBB.",
    "edit.versionSkew": "B\u1EA3n ghi \u0111\xE3 thay \u0111\u1ED5i k\u1EC3 t\u1EEB khi b\u1EA1n m\u1EDF \u2014 t\u1EA3i l\u1EA1i r\u1ED3i th\u1EED l\u1EA1i.",
    "merge.person": "G\u1ED9p contact",
    "merge.org": "G\u1ED9p c\xF4ng ty",
    "merge.searchPlaceholder": "T\xECm ki\u1EBFm\u2026",
    "merge.pickTarget": "Ch\u1ECDn b\u1EA3n ghi \u0111\u01B0\u1EE3c gi\u1EEF l\u1EA1i",
    "merge.confirm": "G\u1ED9p {source} v\xE0o {target}? {source} s\u1EBD \u0111\u01B0\u1EE3c l\u01B0u tr\u1EEF.",
    "merge.submit": "G\u1ED9p",
    "tab.overview": "T\u1ED5ng quan",
    "tab.relationships": "Ng\u01B0\u1EDDi & c\xF4ng ty",
    "tab.partner": "\u0110\u1ED1i t\xE1c",
    "tab.rollup": "T\u1ED5ng h\u1EE3p",
    "tab.history": "L\u1ECBch s\u1EED",
    "rollup.weightedPipeline": "Pipeline theo tr\u1ECDng s\u1ED1",
    "rollup.closedWon": "\u0110\xE3 th\u1EAFng (qu\xFD hi\u1EC7n t\u1EA1i)",
    "rollup.activity30d": "Ho\u1EA1t \u0111\u1ED9ng (30 ng\xE0y)",
    "rollup.accounts": "T\xE0i kho\u1EA3n \u0111\xE3 g\u1ED9p",
    "rollup.excluded": "\u0110\xE3 lo\u1EA1i tr\u1EEB {count} t\xE0i kho\u1EA3n b\u1EA1n kh\xF4ng xem \u0111\u01B0\u1EE3c",
    "rollup.fxUnavailable": "Thi\u1EBFu m\u1ED9t t\u1EF7 gi\xE1 quy \u0111\u1ED5i \u2014 kh\xF4ng t\xEDnh \u0111\u01B0\u1EE3c s\u1ED1 t\u1ED5ng h\u1EE3p.",
    "rollup.computedAt": "T\xEDnh l\xFAc {when}",
    "nav.partners": "\u0110\u1ED1i t\xE1c",
    "partner.setup": "\u0110\u1EB7t l\xE0m \u0111\u1ED1i t\xE1c",
    "partner.edit": "S\u1EEDa \u0111\u1ED1i t\xE1c",
    "partner.none": "Ch\u01B0a ph\u1EA3i \u0111\u1ED1i t\xE1c",
    "partner.organization": "T\u1ED5 ch\u1EE9c",
    "partner.role": "Vai tr\xF2 \u0111\u1ED1i t\xE1c",
    "partner.roleAll": "T\u1EA5t c\u1EA3 vai tr\xF2",
    "partner.certStatus": "Tr\u1EA1ng th\xE1i ch\u1EE9ng nh\u1EADn",
    "partner.certStatusAll": "T\u1EA5t c\u1EA3 tr\u1EA1ng th\xE1i",
    "partner.marginTier": "B\u1EADc bi\xEAn l\u1EE3i nhu\u1EADn",
    "partner.stage": "Giai \u0111o\u1EA1n quan h\u1EC7",
    "partner.nextStep": "B\u01B0\u1EDBc ti\u1EBFp theo",
    "partner.nextStepDue": "H\u1EA1n b\u01B0\u1EDBc ti\u1EBFp theo",
    "partner.servedSegments": "Segment ph\u1EE5c v\u1EE5",
    "partner.servedSegmentsHint": "ph\xE2n t\xE1ch b\u1EB1ng d\u1EA5u ph\u1EA9y",
    "partner.role.hosting": "Hosting",
    "partner.role.consulting": "T\u01B0 v\u1EA5n",
    "partner.role.strategic": "Chi\u1EBFn l\u01B0\u1EE3c",
    "partner.cert.applied": "\u0110\xE3 n\u1ED9p h\u1ED3 s\u01A1",
    "partner.cert.certified": "\u0110\xE3 ch\u1EE9ng nh\u1EADn",
    "partner.cert.suspended": "\u0110\xE3 t\u1EA1m ng\u01B0ng",
    "partner.marginTier.tier1": "B\u1EADc 1 (15%)",
    "partner.marginTier.tier2": "B\u1EADc 2 (20%)",
    "partner.marginTier.tier3": "B\u1EADc 3 (25%)",
    "partner.stage.research": "Nghi\xEAn c\u1EE9u",
    "partner.stage.identified": "\u0110\xE3 x\xE1c \u0111\u1ECBnh",
    "partner.stage.contacted": "\u0110\xE3 li\xEAn h\u1EC7",
    "partner.stage.inConversation": "\u0110ang trao \u0111\u1ED5i",
    "partner.stage.fitConfirmed": "\u0110\xE3 x\xE1c nh\u1EADn ph\xF9 h\u1EE3p",
    "partner.stage.agreementPending": "Ch\u1EDD k\xFD tho\u1EA3 thu\u1EADn",
    "partner.stage.active": "\u0110ang ho\u1EA1t \u0111\u1ED9ng",
    "partner.stage.activeReferring": "\u0110ang ho\u1EA1t \u0111\u1ED9ng \u2014 c\xF3 gi\u1EDBi thi\u1EC7u",
    "partner.stage.dormant": "T\u1EA1m l\u1EAFng",
    "partner.stage.noFit": "Kh\xF4ng ph\xF9 h\u1EE3p",
    "rel.add": "Th\xEAm quan h\u1EC7",
    "rel.kind": "Lo\u1EA1i",
    "rel.role": "Vai tr\xF2",
    "rel.startedAt": "B\u1EAFt \u0111\u1EA7u",
    "rel.endedAt": "K\u1EBFt th\xFAc",
    "rel.current": "hi\u1EC7n t\u1EA1i",
    "rel.remove": "G\u1EE1",
    "rel.removeConfirm": "B\u1EA1n ch\u1EAFc ch\u1EE9? Thao t\xE1c n\xE0y g\u1EE1 quan h\u1EC7 \u2014 kh\xF4ng c\xF3 n\xFAt ho\xE0n t\xE1c.",
    "rel.empty": "Ch\u01B0a c\xF3 quan h\u1EC7 n\xE0o",
    "rel.counterparty": "Li\xEAn k\u1EBFt v\u1EDBi",
    "rel.dates": "Th\u1EDDi gian",
    "rel.pickCounterparty": "Ch\u1ECDn b\xEAn c\xF2n l\u1EA1i",
    "rel.addConfirm": "Th\xEAm li\xEAn k\u1EBFt {kind} t\u1EDBi {target}.",
    "rel.kind.employment": "Vi\u1EC7c l\xE0m",
    "rel.kind.dealStakeholder": "B\xEAn li\xEAn quan deal",
    "rel.kind.projectStakeholder": "B\xEAn li\xEAn quan d\u1EF1 \xE1n",
    "rel.kind.partnerOf": "\u0110\u1ED1i t\xE1c c\u1EE7a",
    "rel.kind.referredBy": "\u0110\u01B0\u1EE3c gi\u1EDBi thi\u1EC7u b\u1EDFi",
    "rel.kind.coSellWith": "B\xE1n chung v\u1EDBi",
    "common.error": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c m\xE0n h\xECnh n\xE0y.",
    "common.errorNoCause": "Y\xEAu c\u1EA7u th\u1EA5t b\u1EA1i. Kh\xF4ng c\xF3 nguy\xEAn nh\xE2n n\xE0o \u0111\u01B0\u1EE3c b\xE1o v\u1EC1.",
    "common.retry": "Th\u1EED l\u1EA1i",
    "common.empty": "Ch\u01B0a c\xF3 g\xEC \u1EDF \u0111\xE2y.",
    "common.saving": "\u0110ang l\u01B0u\u2026",
    "app.errorTitle": "M\xE0n h\xECnh n\xE0y \u0111\xE3 ng\u1EEBng ho\u1EA1t \u0111\u1ED9ng.",
    "app.errorBody": "H\xE3y th\u1EED l\u1EA1i. N\u1EBFu v\u1EABn ti\u1EBFp t\u1EE5c l\u1ED7i, h\xE3y t\u1EA3i l\u1EA1i trang.",
    "app.errorRetry": "Th\u1EED l\u1EA1i",
    "list.search": "T\xECm ki\u1EBFm",
    "list.sort": "S\u1EAFp x\u1EBFp",
    "list.showArchived": "Hi\u1EC7n m\u1EE5c l\u01B0u tr\u1EEF",
    "list.loadMore": "T\u1EA3i th\xEAm",
    "list.sortNewest": "M\u1EDBi nh\u1EA5t",
    "list.sortScore": "\u0110i\u1EC3m",
    "list.viewAll": "T\u1EA5t c\u1EA3",
    "list.viewAZ": "A\u2013Z",
    "list.viewHighestScore": "\u0110i\u1EC3m cao nh\u1EA5t",
    "list.viewHot": "Ti\u1EC1m n\u0103ng cao",
    "list.overlayReadOnly": "S\u1EAFp x\u1EBFp v\xE0 b\u1ED9 l\u1ECDc \u0111\u1ECDc qua HubSpot \u2014 h\xE3y m\u1EDF b\xEAn \u0111\xF3",
    "table.range": "{first}\u2013{last} trong {count} {unit}",
    "table.prev": "\u2039 Tr\u01B0\u1EDBc",
    "table.next": "Sau \u203A",
    "table.rowsPerPage": "S\u1ED1 d\xF2ng m\u1ED7i trang",
    "table.perPage": "{count} m\u1ED7i trang",
    "table.sortedBy": "s\u1EAFp x\u1EBFp theo {column}",
    "table.columns": "C\u1ED9t",
    "table.shownColumns": "C\u1ED9t hi\u1EC3n th\u1ECB",
    "table.compact": "Thu g\u1ECDn",
    "table.sortBy": "S\u1EAFp x\u1EBFp theo {column}",
    "table.clearFilter": "B\u1ECF b\u1ED9 l\u1ECDc {filter}",
    "table.noMatches": "Kh\xF4ng c\xF3 {unit} n\xE0o kh\u1EDBp v\u1EDBi b\u1ED9 l\u1ECDc n\xE0y.",
    "table.clearFilters": "B\u1ECF b\u1ED9 l\u1ECDc",
    "table.none": "Ch\u01B0a c\xF3 {unit} n\xE0o.",
    "table.actions": "Thao t\xE1c",
    "table.rangeLoaded": "{first}\u2013{last} trong {count} {unit} \u0111\xE3 t\u1EA3i",
    "unit.contacts": "li\xEAn h\u1EC7",
    "unit.companies": "c\xF4ng ty",
    "unit.leads": "kh\xE1ch h\xE0ng ti\u1EC1m n\u0103ng",
    "unit.partners": "\u0111\u1ED1i t\xE1c",
    "unit.products": "s\u1EA3n ph\u1EA9m",
    "unit.offerTemplates": "m\u1EABu b\xE1o gi\xE1",
    "table.filter": "B\u1ED9 l\u1ECDc",
    "table.filterSearch": "T\xECm thu\u1ED9c t\xEDnh",
    "table.addFilter": "Th\xEAm b\u1ED9 l\u1ECDc",
    "table.filterIs": "l\xE0",
    "table.filterCondition": "\u0110i\u1EC1u ki\u1EC7n",
    "table.filterMore": "Thao t\xE1c kh\xE1c cho b\u1ED9 l\u1ECDc {filter}",
    "table.deleteFilter": "X\xF3a b\u1ED9 l\u1ECDc n\xE0y",
    "table.filterValueSearch": "T\xECm gi\xE1 tr\u1ECB {filter}",
    "table.filterTypeToSearch": "Nh\u1EADp \u0111\u1EC3 t\xECm",
    "table.filterSearching": "\u0110ang t\xECm\u2026",
    "table.filterSearchFailed": "T\xECm ki\u1EBFm th\u1EA5t b\u1EA1i. H\xE3y th\u1EED l\u1EA1i.",
    "table.filterNoMatches": "Kh\xF4ng c\xF3 k\u1EBFt qu\u1EA3.",
    "overlay.unavailable": "Kh\xF4ng d\xF9ng \u0111\u01B0\u1EE3c khi \u0111ang \u0111\u1ECDc t\u1EEB HubSpot \u2014 h\xE3y m\u1EDF b\xEAn HubSpot",
    "overlay.chipLabel": "\u0110ang \u0111\u1ECDc t\u1EEB HubSpot",
    "overlay.chipAria": "B\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y \u0111\u1ECDc b\u1EA3n ghi t\u1EEB b\u1EA3n sao HubSpot thay v\xEC c\xE1c b\u1EA3ng g\u1ED1c. H\xE3y m\u1EDF C\xE0i \u0111\u1EB7t \u2192 Overlay \u0111\u1EC3 qu\u1EA3n l\xFD k\u1EBFt n\u1ED1i.",
    "overlay.refused": "Kh\xF4ng d\xF9ng \u0111\u01B0\u1EE3c khi \u0111ang \u0111\u1ECDc t\u1EEB HubSpot \u2014 b\u1EA3n sao kh\xF4ng ph\u1EE5c v\u1EE5 \u0111\u01B0\u1EE3c l\u01B0\u1EE3t ghi n\xE0y.",
    "overlay.filterUnsupported": "B\u1ED9 l\u1ECDc hay c\xE1ch s\u1EAFp x\u1EBFp n\xE0y kh\xF4ng d\xF9ng \u0111\u01B0\u1EE3c khi \u0111ang \u0111\u1ECDc t\u1EEB HubSpot \u2014 h\xE3y b\u1ECF \u0111i r\u1ED3i th\u1EED l\u1EA1i.",
    "overlay.emptyOwnerHint": "Danh s\xE1ch tr\u1ED1ng \u1EDF \u0111\xE2y th\u01B0\u1EDDng c\xF3 ngh\u0129a l\xE0 email HubSpot c\u1EE7a ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch kh\xF4ng kh\u1EDBp ng\u01B0\u1EDDi d\xF9ng n\xE0o trong t\u1ED5 ch\u1EE9c, ch\u1EE9 kh\xF4ng ph\u1EA3i portal HubSpot tr\u1ED1ng.",
    "overlay.partialWriteBack": "Ch\u1EC9 nh\u1EEFng tr\u01B0\u1EDDng HubSpot ch\u1EA5p nh\u1EADn m\u1EDBi \u0111\u01B0\u1EE3c ghi ng\u01B0\u1EE3c l\u1EA1i \u2014 m\u1ECDi th\u1EE9 kh\xE1c \u1EDF \u0111\xE2y, k\u1EC3 c\u1EA3 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh v\xE0 ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch, ho\xE0n to\xE0n kh\xF4ng \u0111\u01B0\u1EE3c \xE1p d\u1EE5ng; gi\xE1 tr\u1ECB hi\u1EC7n t\u1EA1i b\xEAn HubSpot v\u1EABn gi\u1EEF nguy\xEAn.",
    "overlay.title": "B\u1EA3n sao HubSpot",
    "overlay.sub": "K\u1EBFt n\u1ED1i CRM \u0111ang d\xF9ng c\u1EE7a t\u1ED5 ch\u1EE9c \u0111\u1EC3 b\u1EA3n ghi \u0111\u01B0\u1EE3c \u0111\u1ECDc t\u1EEB b\u1EA3n sao c\u1EE7a CRM \u0111\xF3 thay v\xEC c\xE1c b\u1EA3ng g\u1ED1c.",
    "overlay.loading": "\u0110ang t\u1EA3i k\u1EBFt n\u1ED1i t\u1EDBi CRM \u0111ang d\xF9ng\u2026",
    "overlay.notConfigured": "Ch\u1EBF \u0111\u1ED9 Overlay ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y.",
    "overlay.loadFailed": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i t\u1EDBi CRM \u0111ang d\xF9ng.",
    "overlay.empty": "Ch\u01B0a k\u1EBFt n\u1ED1i CRM \u0111ang d\xF9ng n\xE0o. H\xE3y k\u1EBFt n\u1ED1i HubSpot \u0111\u1EC3 \u0111\u1ECDc b\u1EA3n ghi t\u1EEB b\u1EA3n sao HubSpot.",
    "overlay.adminOnly": "B\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n k\u1EBFt n\u1ED1i HubSpot.",
    "overlay.region": "Khu v\u1EF1c",
    "overlay.regionEu1": "EU",
    "overlay.regionUs": "Hoa K\u1EF3",
    "overlay.token": "Token private app",
    "overlay.tokenHint": "\u0110\u01B0\u1EE3c ni\xEAm phong v\xE0o kho kho\xE1; kh\xF4ng hi\u1EC3n th\u1ECB l\u1EA1i l\u1EA7n n\xE0o n\u1EEFa.",
    "overlay.connect": "K\u1EBFt n\u1ED1i HubSpot",
    "overlay.reconnect": "K\u1EBFt n\u1ED1i l\u1EA1i",
    "overlay.connectConfirmTitle": "K\u1EBFt n\u1ED1i HubSpot cho c\u1EA3 t\u1ED5 ch\u1EE9c?",
    "overlay.reconnectConfirmTitle": "K\u1EBFt n\u1ED1i l\u1EA1i HubSpot cho c\u1EA3 t\u1ED5 ch\u1EE9c?",
    "overlay.connectConfirmBody": "Thao t\xE1c n\xE0y chuy\u1EC3n ngay ph\u1EA7n \u0111\u1ECDc d\u1EEF li\u1EC7u c\u1EE7a m\u1ECDi ng\u01B0\u1EDDi d\xF9ng sang b\u1EA3n sao HubSpot, v\xE0 b\u1EA3n ghi tr\u1EDF th\xE0nh ch\u1EC9 \u0111\u1ECDc \u1EDF b\u1EA5t c\u1EE9 \u0111\xE2u b\u1EA3n sao kh\xF4ng ph\u1EE5c v\u1EE5 \u0111\u01B0\u1EE3c l\u01B0\u1EE3t ghi. Vi\u1EC7c n\xE0y \u1EA3nh h\u01B0\u1EDFng to\xE0n b\u1ED9 b\u1EA3n c\xE0i \u0111\u1EB7t, kh\xF4ng ch\u1EC9 phi\xEAn c\u1EE7a ri\xEAng b\u1EA1n.",
    "overlay.statusActive": "\u0110\xE3 k\u1EBFt n\u1ED1i",
    "overlay.statusRevoked": "\u0110\xE3 thu h\u1ED3i",
    "overlay.statusError": "L\u1ED7i \u0111\u1ED3ng b\u1ED9",
    "overlay.connectedAt": "K\u1EBFt n\u1ED1i {at}",
    "overlay.syncTitle": "\u0110\u1ED3ng b\u1ED9 b\u1EA3n sao",
    "overlay.syncLoading": "\u0110ang t\u1EA3i tr\u1EA1ng th\xE1i \u0111\u1ED3ng b\u1ED9\u2026",
    "overlay.syncLoadFailed": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c tr\u1EA1ng th\xE1i \u0111\u1ED3ng b\u1ED9.",
    "overlay.syncEmpty": "Ch\u01B0a \u0111\u1ED3ng b\u1ED9 \u0111\u01B0\u1EE3c g\xEC.",
    "overlay.syncStateFresh": "M\u1EDBi nh\u1EA5t",
    "overlay.syncStatePending": "Ch\u1EDD \u0111\u1ED3ng b\u1ED9",
    "overlay.syncStateStale": "\u0110\xE3 c\u0169",
    "overlay.backfillDone": "\u0110\xE3 n\u1EA1p xong d\u1EEF li\u1EC7u c\u0169",
    "overlay.backfillPending": "\u0110ang n\u1EA1p d\u1EEF li\u1EC7u c\u0169",
    "overlay.lastSynced": "\u0110\u1ED3ng b\u1ED9 l\u1EA7n cu\u1ED1i {at}",
    "overlay.neverSynced": "Ch\u01B0a \u0111\u1ED3ng b\u1ED9 l\u1EA7n n\xE0o",
    "overlay.budgetTitle": "H\u1EA1n m\u1EE9c API",
    "overlay.budgetLoading": "\u0110ang t\u1EA3i c\u1EEDa s\u1ED5 h\u1EA1n m\u1EE9c\u2026",
    "overlay.budgetLoadFailed": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c c\u1EEDa s\u1ED5 h\u1EA1n m\u1EE9c.",
    "overlay.budgetHeadroom": "C\xF2n d\u01B0: {headroom}",
    "overlay.budgetSources": "Force-fresh {forceFresh} \xB7 Poller {poller} \xB7 Capture {capture}",
    "overlay.budgetSearch": "API t\xECm ki\u1EBFm: {consumed} / {limit} m\u1ED7i gi\xE2y",
    "overlay.bandOk": "\u1ED4n \u0111\u1ECBnh",
    "overlay.bandWarn": "S\u1EAFp ch\u1EA1m gi\u1EDBi h\u1EA1n",
    "overlay.bandShed": "\u0110ang gi\u1EA3m t\u1EA3i",
    "overlay.reconcile": "\u0110\u1ED3ng b\u1ED9 ngay",
    "overlay.reconcileQueued": "\u0110\xE3 x\u1EBFp h\xE0ng l\u01B0\u1EE3t qu\xE9t \u2014 worker s\u1EBD nh\u1EADn \u1EDF l\u1EA7n ki\u1EC3m tra k\u1EBF ti\u1EBFp (kho\u1EA3ng 2 ph\xFAt m\u1ED9t l\u1EA7n).",
    "overlay.disconnect": "Ng\u1EAFt k\u1EBFt n\u1ED1i",
    "overlay.disconnectTitle": "Ng\u1EAFt k\u1EBFt n\u1ED1i HubSpot?",
    "overlay.disconnectBody": "Thao t\xE1c n\xE0y xo\xE1 s\u1EA1ch d\u1EEF li\u1EC7u \u0111\xE3 sao v\xE0 chuy\u1EC3n t\u1ED5 ch\u1EE9c v\u1EC1 d\xF9ng b\u1EA3n ghi g\u1ED1c. Nh\u1EADt k\xFD ki\u1EC3m to\xE1n v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF.",
    "overlay.userMap.title": "\xC1nh x\u1EA1 ng\u01B0\u1EDDi d\xF9ng c\u1EE7a b\u1EA3n sao",
    "overlay.userMap.sub": "M\u1ED7i ng\u01B0\u1EDDi d\xF9ng c\u1EE7a t\u1ED5 ch\u1EE9c t\u01B0\u01A1ng \u1EE9ng v\u1EDBi ng\u01B0\u1EDDi d\xF9ng {principal} n\xE0o. \xC1nh x\u1EA1 n\xE0y quy\u1EBFt \u0111\u1ECBnh to\xE0n b\u1ED9 nh\u1EEFng g\xEC h\u1ECD th\u1EA5y trong b\u1EA3n sao.",
    "overlay.userMap.cost": "Ng\u01B0\u1EDDi d\xF9ng kh\xF4ng c\xF3 \xE1nh x\u1EA1 s\u1EBD kh\xF4ng th\u1EA5y b\u1EA3n ghi \u0111\xE3 sao n\xE0o \u2014 danh s\xE1ch c\u1EE7a h\u1ECD tr\u1EA3 v\u1EC1 tr\u1ED1ng.",
    "overlay.userMap.loading": "\u0110ang t\u1EA3i \xE1nh x\u1EA1 ng\u01B0\u1EDDi d\xF9ng\u2026",
    "overlay.userMap.loadFailed": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 ng\u01B0\u1EDDi d\xF9ng.",
    "overlay.userMap.adminOnly": "B\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n xem ai \u0111\xE3 \u0111\u01B0\u1EE3c \xE1nh x\u1EA1.",
    "overlay.userMap.notOverlay": "T\u1ED5 ch\u1EE9c n\xE0y \u0111\u1ECDc t\u1EEB c\xE1c b\u1EA3ng g\u1ED1c, n\xEAn kh\xF4ng c\xF3 g\xEC \u0111\u1EC3 \xE1nh x\u1EA1.",
    "overlay.userMap.notConfigured": "Ch\u1EBF \u0111\u1ED9 Overlay ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y.",
    "overlay.userMap.empty": "T\u1ED5 ch\u1EE9c n\xE0y kh\xF4ng c\xF3 ng\u01B0\u1EDDi d\xF9ng n\xE0o \u0111\u1EC3 \xE1nh x\u1EA1.",
    "overlay.userMap.view": "Nh\xF3m theo",
    "overlay.userMap.viewByUser": "Theo ng\u01B0\u1EDDi d\xF9ng",
    "overlay.userMap.viewByOwner": "Theo ng\u01B0\u1EDDi d\xF9ng {principal}",
    "overlay.userMap.principal.hubspot": "HubSpot",
    "overlay.userMap.principal.generic": "CRM \u0111\xE3 k\u1EBFt n\u1ED1i",
    "overlay.userMap.you": "B\u1EA1n",
    "overlay.userMap.matchEmail": "Kh\u1EDBp theo email",
    "overlay.userMap.matchManual": "\u0110\u1EB7t th\u1EE7 c\xF4ng",
    "overlay.userMap.map": "G\xE1n \xE1nh x\u1EA1\u2026",
    "overlay.userMap.change": "\u0110\u1ED5i \xE1nh x\u1EA1\u2026",
    "overlay.userMap.unmap": "B\u1ECF \xE1nh x\u1EA1",
    "overlay.userMap.cancel": "Hu\u1EF7",
    "overlay.userMap.pickerLabel": "T\xECm ng\u01B0\u1EDDi d\xF9ng {principal}",
    "overlay.userMap.truncated": "Danh b\u1EA1 {principal} d\xE0i h\u01A1n danh s\xE1ch n\xE0y \u2014 ng\u01B0\u1EDDi b\u1EA1n kh\xF4ng t\xECm th\u1EA5y \u1EDF \u0111\xE2y c\xF3 th\u1EC3 n\u1EB1m ngo\xE0i ph\u1EA7n \u0111\xE3 t\u1EA3i.",
    "overlay.userMap.directoryFailed": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c danh b\u1EA1 {principal}, n\xEAn hi\u1EC7n ch\u01B0a ch\u1ECDn \u0111\u01B0\u1EE3c ai.",
    "overlay.userMap.notMapped": "Ch\u01B0a \xE1nh x\u1EA1",
    "overlay.userMap.chip.noEmailMatch": "Kh\xF4ng kh\u1EDBp email",
    "overlay.userMap.chip.ambiguousEmail": "Email tr\xF9ng nhi\u1EC1u ng\u01B0\u1EDDi",
    "overlay.userMap.chip.blockedByAdmin": "Qu\u1EA3n tr\u1ECB vi\xEAn \u0111\xE3 b\u1ECF \xE1nh x\u1EA1",
    "overlay.userMap.chip.notYetSynced": "Ch\u01B0a \u0111\u1ED3ng b\u1ED9",
    "overlay.userMap.chip.directoryUnavailable": "Ch\u01B0a r\xF5 l\xFD do",
    "overlay.userMap.reason.noEmailMatch": "Kh\xF4ng ng\u01B0\u1EDDi d\xF9ng {principal} n\xE0o c\xF3 \u0111\u1ECBa ch\u1EC9 email n\xE0y.",
    "overlay.userMap.reason.ambiguousEmail": "Hai ng\u01B0\u1EDDi d\xF9ng {principal} tr\u1EDF l\xEAn d\xF9ng chung \u0111\u1ECBa ch\u1EC9 email n\xE0y, n\xEAn kh\xF4ng th\u1EC3 kh\u1EDBp t\u1EF1 \u0111\u1ED9ng m\u1ED9t c\xE1ch an to\xE0n.",
    "overlay.userMap.reason.blockedByAdmin": "M\u1ED9t qu\u1EA3n tr\u1ECB vi\xEAn \u0111\xE3 b\u1ECF \xE1nh x\u1EA1 ng\u01B0\u1EDDi d\xF9ng n\xE0y, v\xE0 vi\u1EC7c kh\u1EDBp t\u1EF1 \u0111\u1ED9ng s\u1EBD kh\xF4ng \xE1nh x\u1EA1 l\u1EA1i.",
    "overlay.userMap.reason.notYetSynced": "Danh b\u1EA1 {principal} ch\u01B0a li\u1EC7t k\xEA ng\u01B0\u1EDDi d\xF9ng n\xE0y.",
    "overlay.userMap.reason.directoryUnavailable": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c tr\u1ECDn danh b\u1EA1 {principal}, n\xEAn kh\xF4ng suy ra \u0111\u01B0\u1EE3c l\xFD do.",
    "overlay.userMap.staleChip": "Kh\xF4ng c\xF2n trong danh b\u1EA1 {principal}",
    "overlay.userMap.staleNote": "\xC1nh x\u1EA1 th\u1EE7 c\xF4ng n\xE0y kh\xF4ng m\u1EDF th\xEAm quy\u1EC1n xem n\xE0o. H\u1EC7 th\u1ED1ng ch\u1EC9 b\xE1o l\u1EA1i, kh\xF4ng bao gi\u1EDD t\u1EF1 g\u1EE1 \u2014 quy\u1EBFt \u0111\u1ECBnh v\u1EABn thu\u1ED9c v\u1EC1 b\u1EA1n.",
    "overlay.userMap.unmapTitle": "B\u1ECF \xE1nh x\u1EA1 ng\u01B0\u1EDDi d\xF9ng n\xE0y?",
    "overlay.userMap.unmapSelfTitle": "B\u1ECF \xE1nh x\u1EA1 c\u1EE7a ch\xEDnh b\u1EA1n?",
    "overlay.userMap.unmapBody": "{user} s\u1EBD kh\xF4ng c\xF2n th\u1EA5y b\u1EA3n ghi \u0111\xE3 sao n\xE0o cho \u0111\u1EBFn khi \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 l\u1EA1i.",
    "overlay.userMap.unmapSelfBody": "B\u1EA1n s\u1EBD kh\xF4ng c\xF2n th\u1EA5y b\u1EA3n ghi \u0111\xE3 sao n\xE0o cho \u0111\u1EBFn khi \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 l\u1EA1i. Tab n\xE0y v\u1EABn m\u1EDF \u0111\u01B0\u1EE3c, n\xEAn b\u1EA1n c\xF3 th\u1EC3 ho\xE0n t\xE1c t\u1EA1i \u0111\xE2y.",
    "overlay.userMap.sharedSeat": "D\xF9ng chung \u2014 {count} ng\u01B0\u1EDDi d\xF9ng",
    "overlay.userMap.ownerEmpty": "Ch\u01B0a ai \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 t\u1EDBi ng\u01B0\u1EDDi d\xF9ng {principal}.",
    "overlay.userMap.unmappedCountOne": "1 ng\u01B0\u1EDDi d\xF9ng ch\u01B0a \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 v\xE0 kh\xF4ng hi\u1EC7n \u1EDF \u0111\xE2y \u2014 h\xE3y chuy\u1EC3n sang Theo ng\u01B0\u1EDDi d\xF9ng \u0111\u1EC3 x\u1EED l\xFD.",
    "overlay.userMap.unmappedCount": "{count} ng\u01B0\u1EDDi d\xF9ng ch\u01B0a \u0111\u01B0\u1EE3c \xE1nh x\u1EA1 v\xE0 kh\xF4ng hi\u1EC7n \u1EDF \u0111\xE2y \u2014 h\xE3y chuy\u1EC3n sang Theo ng\u01B0\u1EDDi d\xF9ng \u0111\u1EC3 x\u1EED l\xFD.",
    "overlay.userMap.partialView": "C\xE1ch nh\xF3m v\xE0 s\u1ED1 \u0111\u1EBFm n\xE0y ch\u1EC9 t\xEDnh nh\u1EEFng ng\u01B0\u1EDDi d\xF9ng \u0111\xE3 t\u1EA3i. H\xE3y t\u1EA3i th\xEAm \u0111\u1EC3 xem ph\u1EA7n c\xF2n l\u1EA1i.",
    "people.name": "T\xEAn",
    "people.email": "Email",
    "people.capturedBy": "Ghi nh\u1EADn b\u1EDFi",
    "person.consent": "Ch\u1EA5p thu\u1EADn",
    "consent.grant": "C\u1EA5p ch\u1EA5p thu\u1EADn",
    "consent.withdraw": "R\xFAt l\u1EA1i",
    "consent.doubleOptIn": "Ph\xE1t h\xE0nh x\xE1c nh\u1EADn k\xE9p",
    "consent.doiIssued": "Token d\xF9ng m\u1ED9t l\u1EA7n (ch\u1EC9 hi\u1EC7n m\u1ED9t l\u1EA7n):",
    "consent.doiExpires": "H\u1EBFt h\u1EA1n",
    "consent.noRecord": "ch\u01B0a ghi nh\u1EADn",
    "consent.noPurposes": "T\u1ED5 ch\u1EE9c n\xE0y ch\u01B0a theo d\xF5i m\u1EE5c \u0111\xEDch ch\u1EA5p thu\u1EADn n\xE0o.",
    "consent.defaultDeny": "Vi\u1EC7c g\u1EEDi ra m\u1EB7c \u0111\u1ECBnh b\u1ECB t\u1EEB ch\u1ED1i theo t\u1EEBng m\u1EE5c \u0111\xEDch: m\u1ED9t l\u01B0\u1EE3t g\u1EEDi b\u1ECB ch\u1EB7n tr\u1EEB khi c\xF3 s\u1EF1 ch\u1EA5p thu\u1EADn \u0111ang hi\u1EC7u l\u1EF1c v\xE0 c\xF3 b\u1EB1ng ch\u1EE9ng cho \u0111\xFAng m\u1EE5c \u0111\xEDch \u0111\xF3. Ch\u1EA5p thu\u1EADn cho m\u1ED9t m\u1EE5c \u0111\xEDch kh\xF4ng bao gi\u1EDD cho ph\xE9p m\u1ED9t m\u1EE5c \u0111\xEDch kh\xE1c.",
    "consent.proofLog": "Nh\u1EADt k\xFD b\u1EB1ng ch\u1EE9ng",
    "consent.proofEmpty": "Ch\u01B0a ghi nh\u1EADn quy\u1EBFt \u0111\u1ECBnh ch\u1EA5p thu\u1EADn n\xE0o cho m\u1EE5c \u0111\xEDch n\xE0y. Nh\u1EADt k\xFD tr\u1ED1ng l\xE0 trung th\u1EF1c, kh\xF4ng ph\u1EA3i thi\u1EBFu s\xF3t.",
    "consent.sourceUnknown": "kh\xF4ng ghi nh\u1EADn ngu\u1ED3n",
    "consent.tokenLabel": "Token x\xE1c nh\u1EADn",
    "consent.tokenHint": "M\u1EE5c \u0111\xEDch n\xE0y c\u1EA7n x\xE1c nh\u1EADn k\xE9p: h\xE3y d\xE1n token d\xF9ng m\u1ED9t l\u1EA7n \u0111\u1EC3 s\u1EF1 ch\u1EA5p thu\u1EADn c\xF3 hi\u1EC7u l\u1EF1c.",
    "consent.actorHuman": "Ng\u01B0\u1EDDi",
    "consent.actorAgent": "Agent",
    "consent.actorSystem": "H\u1EC7 th\u1ED1ng",
    "consent.actorConnector": "Connector",
    "consent.actorUnknown": "kh\xF4ng ghi nh\u1EADn t\xE1c nh\xE2n",
    "consent.purposesUnavailable": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c danh m\u1EE5c m\u1EE5c \u0111\xEDch ch\u1EA5p thu\u1EADn, n\xEAn hi\u1EC7n ch\u01B0a th\u1EC3 cho bi\u1EBFt m\u1EE5c \u0111\xEDch n\xE0o c\u1EA7n x\xE1c nh\u1EADn k\xE9p.",
    "org.name": "C\xF4ng ty",
    "org.industry": "Ng\xE0nh",
    "org.size": "Quy m\xF4",
    "org.classification": "Lo\u1EA1i",
    // Offered only where there is no partner programme yet: the tab that holds
    // the form appears once one exists, so this is how the first one is made.
    // Where the account stands with us, and what it is to us — the two
    // questions the retired classification answered with one value.
    "org.lifecycle": "Tr\u1EA1ng th\xE1i t\xE0i kho\u1EA3n",
    "org.relationshipTypes": "Quan h\u1EC7 v\u1EDBi ch\xFAng ta",
    "org.lifecycle.unknown": "Ch\u01B0a \u0111\xE1nh gi\xE1",
    "org.lifecycle.target": "M\u1EE5c ti\xEAu",
    "org.lifecycle.prospect": "Ti\u1EC1m n\u0103ng",
    "org.lifecycle.opportunity": "C\u01A1 h\u1ED9i",
    "org.lifecycle.customer": "Kh\xE1ch h\xE0ng",
    "org.lifecycle.former_customer": "Kh\xE1ch h\xE0ng c\u0169",
    "org.lifecycle.disqualified": "\u0110\xE3 lo\u1EA1i",
    "org.relType.customer": "Kh\xE1ch h\xE0ng",
    "org.relType.partner": "\u0110\u1ED1i t\xE1c",
    "org.relType.supplier": "Nh\xE0 cung c\u1EA5p",
    "org.relType.investor": "Nh\xE0 \u0111\u1EA7u t\u01B0",
    "org.relType.portfolio_company": "C\xF4ng ty trong danh m\u1EE5c",
    "org.relType.competitor": "\u0110\u1ED1i th\u1EE7",
    "org.relType.other": "Kh\xE1c",
    // Why a stored fact contradicts its own field. The fact is still shown
    // with its evidence — a reader can tell, and hiding it would be worse.
    "co.factSuspect.phoneShapedLocation": "Tr\xF4ng gi\u1ED1ng s\u1ED1 \u0111i\u1EC7n tho\u1EA1i",
    "co.factSuspect.notAPhone": "Kh\xF4ng gi\u1ED1ng s\u1ED1 \u0111i\u1EC7n tho\u1EA1i",
    "co.factSuspect.notAYear": "Kh\xF4ng gi\u1ED1ng m\u1ED9t n\u0103m",
    "co.factSuspect.notAnEmail": "Kh\xF4ng gi\u1ED1ng \u0111\u1ECBa ch\u1EC9 email",
    "co.factSuspect.notASize": "Kh\xF4ng gi\u1ED1ng quy m\xF4 nh\xE2n s\u1EF1",
    // The three readings the overview leads with, and what performing a
    // suggestion means. "Whose move" is the question the 0-100 score was
    // mistaken for.
    "co.strip.title": "T\xECnh h\xECnh t\xE0i kho\u1EA3n n\xE0y",
    "co.strip.convertedAsOf": "{count} \u0111\xE3 quy \u0111\u1ED5i, t\u1EF7 gi\xE1 t\u1EEB {date}",
    "co.strip.noOpenDeals": "Kh\xF4ng c\xF3 th\u01B0\u01A1ng v\u1EE5 m\u1EDF",
    "co.strip.pipeline": "Pipeline \u0111ang m\u1EDF",
    "co.description.label": "M\xF4 t\u1EA3",
    "co.description.placeholder": "Th\xEAm m\xF4 t\u1EA3 c\xF4ng ty n\xE0y l\xE0m g\xEC",
    "co.chip.linkedin": "LinkedIn",
    "co.strip.netInvoicedLifetime": "\u0110\xE3 xu\u1EA5t h\xF3a \u0111\u01A1n r\xF2ng \xB7 tr\u1ECDn \u0111\u1EDDi",
    "co.strip.netInvoiced": "\u0110\xE3 xu\u1EA5t h\xF3a \u0111\u01A1n r\xF2ng \xB7 12 th\xE1ng",
    "co.strip.overdue": "Qu\xE1 h\u1EA1n",
    "co.strip.finance": "T\xE0i ch\xEDnh",
    "co.strip.financeUnknown": "\u2014",
    "co.strip.fin.noConnection": "K\u1EBFt n\u1ED1i ph\u1EA7n m\u1EC1m k\u1EBF to\xE1n",
    "co.strip.fin.unmapped": "Ch\u01B0a kh\u1EDBp v\u1EDBi kh\xE1ch h\xE0ng n\xE0o",
    "co.strip.fin.syncing": "\u0110ang \u0111\u1ED3ng b\u1ED9\u2026",
    "co.strip.fin.withheld": "B\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n xem t\xE0i ch\xEDnh c\u1EE7a t\xE0i kho\u1EA3n n\xE0y",
    "co.strip.fin.staleFigure": "\u0110\u1ED3ng b\u1ED9 l\u1EA7n cu\u1ED1i \u0111\xE3 l\xE2u \u2014 h\xE3y ki\u1EC3m tra ng\xE0y",
    "co.strip.fin.errorFigure": "\u0110\u1ED3ng b\u1ED9 g\u1EA7n nh\u1EA5t th\u1EA5t b\u1EA1i \u2014 c\xF3 th\u1EC3 kh\xF4ng c\xF2n \u0111\xFAng",
    "co.strip.fin.nothingBilled": "Ch\u01B0a xu\u1EA5t h\xF3a \u0111\u01A1n n\xE0o",
    "co.strip.fin.error": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "co.strip.fin.loading": "\u0110ang t\u1EA3i\u2026",
    "co.strip.unpriced": "Kh\xF4ng c\xF3 gi\xE1 tr\u1ECB quy \u0111\u1ED5i \u0111\u01B0\u1EE3c",
    "co.strip.pricedPartly": "{priced}/{total} th\u01B0\u01A1ng v\u1EE5 c\xF3 gi\xE1 tr\u1ECB",
    "co.strip.expectedClose": "D\u1EF1 ki\u1EBFn ch\u1ED1t",
    "co.strip.health": "Quan h\u1EC7",
    "co.strip.healthOneSided": "M\u1ED9t chi\u1EC1u",
    "co.strip.healthBalanced": "Trao \u0111\u1ED5i c\xE2n b\u1EB1ng",
    "co.strip.replyShare": "{percent}% cu\u1ED9c trao \u0111\u1ED5i l\xE0 t\u1EEB h\u1ECD",
    "co.strip.healthActive": "\u0110ang trao \u0111\u1ED5i",
    "co.strip.healthQuiet": "\u0110\xE3 l\u1EB7ng",
    "co.strip.noInboundEver": "H\u1ECD ch\u01B0a t\u1EEBng li\xEAn h\u1EC7",
    "co.strip.account": "Giai \u0111o\u1EA1n",
    "co.strip.engagement": "\u0110\u1EBFn l\u01B0\u1EE3t ai",
    "co.strip.commercial": "Vi\u1EC7c \u0111ang m\u1EDF",
    "co.strip.engagement.never_contacted": "Ch\u01B0a t\u1EEBng li\xEAn h\u1EC7",
    "co.strip.engagement.active": "\u0110ang trao \u0111\u1ED5i",
    "co.strip.engagement.waiting_on_them": "\u0110ang ch\u1EDD h\u1ECD",
    "co.strip.engagement.waiting_on_us": "\u0110ang ch\u1EDD b\xEAn m\xECnh",
    "co.strip.engagement.dormant": "\u0110\xE3 im \u1EAFng",
    "co.strip.lastBoth": "H\u1ECD vi\u1EBFt {inbound} \xB7 b\xEAn m\xECnh vi\u1EBFt {outbound}",
    "co.strip.never": "ch\u01B0a bao gi\u1EDD",
    "co.strip.openDeals": "{count} \u0111ang m\u1EDF",
    "co.strip.stalled": "{count} \u0111\xECnh tr\u1EC7",
    "co.suggest.act.draftReply": "So\u1EA1n th\u01B0 tr\u1EA3 l\u1EDDi",
    "co.suggest.act.openDeal": "M\u1EDF deal",
    "co.suggest.act.addTask": "Th\xEAm b\u01B0\u1EDBc ti\u1EBFp theo",
    // A conversation shown as one event says what it IS before what it
    // says: the reader is scanning for an event, not a sentence.
    "timeline.group.thread": "{count} tin nh\u1EAFn",
    "timeline.group.threadOne": "1 tin nh\u1EAFn",
    "timeline.group.bulk": "g\u1EEDi t\u1EDBi {count} ng\u01B0\u1EDDi",
    "timeline.group.bulkOne": "g\u1EEDi t\u1EDBi 1 ng\u01B0\u1EDDi",
    "timeline.group.expand": "M\u1EDF",
    "timeline.group.collapse": "\u0110\xF3ng",
    "timeline.group.openThread": "Xem to\xE0n b\u1ED9 lu\u1ED3ng",
    "timeline.group.mayContinue": "c\xF3 th\u1EC3 c\xF2n ti\u1EBFp ph\xEDa tr\u01B0\u1EDBc",
    "tab.people": "Ng\u01B0\u1EDDi",
    "tab.deals": "Deals",
    "tab.tasks": "C\xF4ng vi\u1EC7c",
    "tab.timeline": "L\u1ECBch s\u1EED",
    "tab.documents": "T\xE0i li\u1EC7u",
    "tab.profile": "H\u1ED3 s\u01A1",
    // The brief under the questions it answers, and what kind of claim each
    // sentence makes — a judgment must not read as a stored fact.
    "co.brief.section.snapshot": "H\u1ECD l\xE0 ai",
    "co.brief.section.fit": "V\xEC sao quan tr\u1ECDng v\u1EDBi b\xEAn m\xECnh",
    "co.brief.section.health": "T\xECnh h\xECnh ra sao",
    "co.brief.section.activity": "\u0110\xE3 c\xF3 g\xEC x\u1EA3y ra",
    "co.brief.section.next_step": "N\xEAn l\xE0m g\xEC",
    "co.brief.nature.fact": "D\u1EEF ki\u1EC7n",
    "co.brief.nature.assessment": "Nh\u1EADn \u0111\u1ECBnh",
    "co.brief.nature.recommendation": "G\u1EE3i \xFD",
    "co.details.title": "Chi ti\u1EBFt",
    "co.details.address": "\u0110\u1ECBa ch\u1EC9",
    "co.health.title": "T\xECnh h\xECnh ra sao",
    "co.health.empty": "Ch\u01B0a c\xF3 \u0111\xE1nh gi\xE1 t\xECnh h\xECnh cho c\xF4ng ty n\xE0y.",
    "co.health.dim.relationship": "Quan h\u1EC7",
    "co.health.dim.commercial": "Th\u01B0\u01A1ng m\u1EA1i",
    "co.health.dim.payment": "Thanh to\xE1n",
    "co.health.overall": "T\u1ED5ng th\u1EC3",
    "co.health.ratedOf": "t\u1EEB {rated} tr\xEAn 3",
    "co.health.rating.atRisk": "C\xF3 r\u1EE7i ro",
    "co.health.rating.good": "T\u1ED1t",
    "co.health.rating.strong": "M\u1EA1nh",
    "co.health.payment.overdue": "Hi\u1EC7n c\xF3 kho\u1EA3n qu\xE1 h\u1EA1n.",
    "co.health.payment.late": "Th\u01B0\u1EDDng thanh to\xE1n tr\u1EC5 {days} ng\xE0y.",
    "co.health.payment.onTime": "Thanh to\xE1n \u0111\xFAng h\u1EA1n.",
    "co.health.sinceInbound": "H\u1ECD vi\u1EBFt l\u1EA7n cu\u1ED1i c\xE1ch \u0111\xE2y {days} ng\xE0y",
    "co.health.replyBalance": "{percent}% l\u01B0\u1EE3t trao \u0111\u1ED5i \u0111\u1EBFn t\u1EEB h\u1ECD",
    "co.health.activeContacts": "{count} ng\u01B0\u1EDDi \u1EDF \u0111\xE2y \u0111\xE3 t\u1EEBng t\u01B0\u01A1ng t\xE1c",
    "co.health.openCommitments": "{count} cam k\u1EBFt \u0111ang m\u1EDF",
    "co.health.singleThreaded": "C\u1EA3 t\xE0i kho\u1EA3n n\xE0y ch\u1EC9 d\u1EF1a v\xE0o m\u1ED9t contact",
    "org.partnerSetUp": "Thi\u1EBFt l\u1EADp ch\u01B0\u01A1ng tr\xECnh \u0111\u1ED1i t\xE1c",
    // The classification values a reader sees. The column stores the enum;
    // rendering the enum itself ("prospect") told a German reader nothing and
    // an English one only slightly more.
    "org.class.prospect": "Ti\u1EC1m n\u0103ng",
    "org.class.customer": "Kh\xE1ch h\xE0ng",
    "org.class.agency": "C\xF4ng ty d\u1ECBch v\u1EE5",
    "org.class.reseller": "Nh\xE0 b\xE1n l\u1EA1i",
    "org.class.tech_vendor": "Nh\xE0 cung c\u1EA5p c\xF4ng ngh\u1EC7",
    "org.class.platform": "N\u1EC1n t\u1EA3ng",
    "org.class.partner": "\u0110\u1ED1i t\xE1c",
    "org.class.competitor": "\u0110\u1ED1i th\u1EE7",
    "org.class.other": "Kh\xE1c",
    "org.class.explain": "C\xF4ng ty n\xE0y quan h\u1EC7 th\u1EBF n\xE0o v\u1EDBi b\u1EA1n \u2014 kh\xF4ng ph\u1EA3i giai \u0111o\u1EA1n trong m\u1ED9t deal.",
    "signal.kind.stalled_deal": "Deal \u0111\xECnh tr\u1EC7",
    "signal.kind.champion_left": "Ng\u01B0\u1EDDi \u1EE7ng h\u1ED9 \u0111\xE3 r\u1EDDi \u0111i",
    "signal.kind.reengagement": "\u0110\xE1ng n\u1ED1i l\u1EA1i li\xEAn h\u1EC7",
    "signal.kind.buying_intent": "\xDD \u0111\u1ECBnh mua",
    "signal.kind.risk": "R\u1EE7i ro",
    "signal.kind.other": "Kh\xE1c",
    "signal.kind.contract_ended": "H\u1EE3p \u0111\u1ED3ng s\u1EAFp h\u1EBFt h\u1EA1n",
    "signal.kind.new_opportunity": "C\u01A1 h\u1ED9i m\u1EDBi",
    "signal.kind.commitment_made": "\u0110\xE3 c\xF3 l\u1EDDi h\u1EE9a",
    "signal.kind.ghosted_thread": "Kh\xF4ng h\u1ED3i \u0111\xE1p",
    "co.strip.signal": "\u0110\xE1ng l\u01B0u \xFD",
    "co.routeIn.open": "\u0110\u01B0\u1EDDng ti\u1EBFp c\u1EADn",
    "co.routeIn.title": "Ai b\xEAn m\xECnh trao \u0111\u1ED5i v\u1EDBi {name}",
    "co.routeIn.none": "Ch\u01B0a ai b\xEAn m\xECnh vi\u1EBFt cho h\u1ECD.",
    "co.routeIn.partial": "Kh\xF4ng c\xF3 \u0111\u01B0\u1EDDng ti\u1EBFp c\u1EADn n\xE0o trong s\u1ED1 k\u1EBFt n\u1ED1i m\xE0 trang n\xE0y \u0111\u1ECDc \u0111\u01B0\u1EE3c \u2014 m\u1ED9t s\u1ED1 b\u1ECB gi\u1EEF l\u1EA1i ho\u1EB7c b\u1ECF s\xF3t.",
    "co.routeIn.mayBeMore": "M\u1ED9t s\u1ED1 k\u1EBFt n\u1ED1i b\u1ECB gi\u1EEF l\u1EA1i ho\u1EB7c b\u1ECF s\xF3t, n\xEAn c\xF3 th\u1EC3 c\xF2n n\u1EEFa.",
    "co.routeIn.band.strong": "li\xEAn h\u1EC7 \u0111\u1EC1u \u0111\u1EB7n",
    "co.routeIn.band.some": "c\xF3 li\xEAn h\u1EC7 \xEDt nhi\u1EC1u",
    "co.routeIn.band.faint": "g\u1EA7n nh\u01B0 kh\xF4ng li\xEAn h\u1EC7",
    "co.routeIn.band.unknown": "c\xF3 ghi nh\u1EADn li\xEAn h\u1EC7, ch\u01B0a r\xF5 nh\u1ECBp",
    "record.profile": "H\u1ED3 s\u01A1",
    "record.context": "B\u1ED1i c\u1EA3nh",
    "record.accountContext": "B\u1ED1i c\u1EA3nh t\xE0i kho\u1EA3n",
    "co.pulse.created": "T\u1EA1o {when}",
    "co.pulse.lastExchange": "Trao \u0111\u1ED5i g\u1EA7n nh\u1EA5t {when}",
    "co.pulse.neverTouched": "Ch\u01B0a t\u1EEBng li\xEAn h\u1EC7",
    "co.pulse.owner": "Ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch",
    "co.pulse.strongestLead": "\u0110\u01B0\u1EDDng ti\u1EBFp c\u1EADn",
    "co.pulse.strengthTail.one": "\u2014 contact duy nh\u1EA5t \u1EDF \u0111\xE2y",
    "co.pulse.strengthTail.other": "\u2014 trong {count} contact \u1EDF \u0111\xE2y",
    "co.owner.notInRoster": "Ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch hi\u1EC7n t\u1EA1i (kh\xF4ng c\xF2n trong danh s\xE1ch ng\u01B0\u1EDDi d\xF9ng)",
    "co.pulse.unowned": "Ch\u01B0a giao",
    "co.since.first": "B\u1EA1n \u0111ang m\u1EDF t\xE0i kho\u1EA3n n\xE0y l\u1EA7n \u0111\u1EA7u.",
    "co.partial": "M\u1ED9t ph\u1EA7n trang n\xE0y kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c, n\xEAn c\xF3 th\u1EC3 ch\u01B0a hi\u1EC3n th\u1ECB h\u1EBFt m\u1ECDi th\u1EE9 c\u1EE7a t\xE0i kho\u1EA3n n\xE0y.",
    "evidence.explain": 'Ngu\u1ED3n c\u1EE7a "{value}"',
    "evidence.fullHistory": "L\u1ECBch s\u1EED \u0111\u1EA7y \u0111\u1EE7",
    "co.section.unavailable": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c \u2014 \u0111\xE2y c\xF3 th\u1EC3 ch\u01B0a ph\u1EA3i to\xE0n c\u1EA3nh",
    "finance.title": "T\xE0i ch\xEDnh",
    "finance.titleHistorical": "T\xE0i ch\xEDnh \xB7 l\u1ECBch s\u1EED",
    "finance.none": "Ch\u01B0a ghi nh\u1EADn g\xEC.",
    "finance.noConnection": "Ch\u01B0a k\u1EBFt n\u1ED1i ngu\u1ED3n t\xE0i ch\xEDnh \u2014 h\xE3y k\u1EBFt n\u1ED1i \u0111\u1EC3 th\u1EA5y kh\xE1ch h\xE0ng n\xE0y \u0111\xE3 \u0111\u01B0\u1EE3c xu\u1EA5t h\xF3a \u0111\u01A1n bao nhi\xEAu v\xE0 c\xF3 tr\u1EA3 \u0111\xFAng h\u1EA1n kh\xF4ng",
    "finance.unmapped": "\u0110\xE3 k\u1EBFt n\u1ED1i, nh\u01B0ng c\xF4ng ty n\xE0y ch\u01B0a \u0111\u01B0\u1EE3c kh\u1EDBp v\u1EDBi kh\xE1ch h\xE0ng n\xE0o trong h\u1EC7 th\u1ED1ng k\u1EBF to\xE1n",
    "finance.netInvoiced": "\u0110\xE3 xu\u1EA5t h\xF3a \u0111\u01A1n r\xF2ng \xB7 12 th\xE1ng",
    "finance.openBalance": "C\xF2n n\u1EE3",
    "finance.overdue": "Qu\xE1 h\u1EA1n",
    "finance.behaviour": "H\xE0nh vi thanh to\xE1n",
    "finance.medianAfterDue": "Th\u01B0\u1EDDng {days} ng\xE0y sau h\u1EA1n",
    "finance.medianEarly": "Th\u01B0\u1EDDng s\u1EDBm {days} ng\xE0y",
    "finance.col.invoice": "H\xF3a \u0111\u01A1n",
    "finance.col.issued": "Ng\xE0y xu\u1EA5t",
    "finance.col.due": "H\u1EA1n",
    "finance.col.paid": "\u0110\xE3 tr\u1EA3",
    "finance.paidDaysLate": "tr\u1EC5 {days} ng\xE0y",
    "finance.overdueDays": "qu\xE1 h\u1EA1n {days} ng\xE0y",
    "finance.col.amount": "S\u1ED1 ti\u1EC1n",
    "finance.col.status": "Tr\u1EA1ng th\xE1i",
    "finance.unnumbered": "Kh\xF4ng s\u1ED1",
    "finance.moreInvoices": "C\xF2n h\xF3a \u0111\u01A1n kh\xE1c trong h\u1EC7 th\u1ED1ng k\u1EBF to\xE1n",
    "finance.connect": "K\u1EBFt n\u1ED1i ngu\u1ED3n t\xE0i ch\xEDnh",
    "finance.syncedFrom": "T\u1EEB {provider} \xB7 \u0111\u1ED3ng b\u1ED9 {when}",
    "finance.fromNeverSynced": "T\u1EEB {provider} \xB7 ch\u01B0a \u0111\u1ED3ng b\u1ED9",
    "finance.status.draft": "Nh\xE1p",
    "finance.status.open": "C\xF2n n\u1EE3",
    "finance.status.partiallyPaid": "Tr\u1EA3 m\u1ED9t ph\u1EA7n",
    "finance.status.paid": "\u0110\xE3 tr\u1EA3",
    "finance.status.overdue": "Qu\xE1 h\u1EA1n",
    "finance.status.disputed": "\u0110ang tranh ch\u1EA5p",
    "finance.status.credited": "\u0110\xE3 ghi c\xF3",
    "finance.status.void": "\u0110\xE3 h\u1EE7y",
    "commercial.closes": "ch\u1ED1t {when}",
    "commercial.lastOffer": "B\xE1o gi\xE1 g\u1EA7n nh\u1EA5t \xB7 {deal}",
    "commercial.offerUnnumbered": "B\xE1o gi\xE1",
    "commercial.validUntil": "hi\u1EC7u l\u1EF1c \u0111\u1EBFn {when}",
    "commercial.offer.draft": "Nh\xE1p",
    "commercial.offer.sent": "\u0110\xE3 g\u1EEDi",
    "commercial.offer.accepted": "\u0110\xE3 ch\u1EA5p nh\u1EADn",
    "commercial.offer.rejected": "\u0110\xE3 t\u1EEB ch\u1ED1i",
    "commercial.offer.expired": "H\u1EBFt h\u1EA1n",
    "commercial.offer.superseded": "\u0110\xE3 thay th\u1EBF",
    "co.coverage.contacts": "{count} li\xEAn h\u1EC7",
    "co.coverage.contactsAtLeast": "{count}+ li\xEAn h\u1EC7",
    "co.coverage.untried": "{count} ch\u01B0a t\u1EEBng vi\u1EBFt cho",
    "co.coverage.gaps": "{count} vai tr\xF2 c\xF2n tr\u1ED1ng",
    "co.section.restricted": "\u0110\xE3 \u1EA9n \u2014 vai tr\xF2 c\u1EE7a b\u1EA1n kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c ph\u1EA7n n\xE0y",
    "co.section.unsupported": "Kh\xF4ng c\xF3 \u1EDF ch\u1EBF \u0111\u1ED9 n\xE0y \u2014 h\u1EC7 th\u1ED1ng \u0111ang k\u1EBFt n\u1ED1i kh\xF4ng l\u01B0u d\u1EEF li\u1EC7u \u0111\xF3",
    "co.section.failed": "Ph\u1EA7n n\xE0y kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c.",
    "co.section.retry": "Th\u1EED l\u1EA1i",
    "co.section.stale": "Gi\xE1 tr\u1ECB bi\u1EBFt \u0111\u1EBFn g\u1EA7n nh\u1EA5t \u2014 ch\u01B0a l\xE0m m\u1EDBi t\u1EEB \u0111\xF3",
    "co.section.staleAsOf": "Gi\xE1 tr\u1ECB bi\u1EBFt \u0111\u1EBFn g\u1EA7n nh\u1EA5t, t\xEDnh \u0111\u1EBFn {when}",
    "co.section.partial": "Ch\u1EC9 hi\u1EC3n th\u1ECB m\u1ED9t ph\u1EA7n danh s\xE1ch",
    "co.section.partialCount": "C\xF2n {count} m\u1EE5c ch\u01B0a hi\u1EC3n th\u1ECB",
    "co.next.title": "B\u01B0\u1EDBc ti\u1EBFp theo",
    "co.next.empty": "Kh\xF4ng c\xF3 c\xF4ng vi\u1EC7c n\xE0o \u0111ang m\u1EDF tr\xEAn t\xE0i kho\u1EA3n n\xE0y.",
    "co.next.overdue": "Qu\xE1 h\u1EA1n",
    "co.next.due": "H\u1EA1n {when}",
    "co.next.undated": "Ch\u01B0a c\xF3 ng\xE0y",
    "co.next.done": "\u0110\xE1nh d\u1EA5u xong",
    "co.next.assignee": "Ng\u01B0\u1EDDi x\u1EED l\xFD",
    "co.people.title": "Ng\u01B0\u1EDDi",
    "co.people.empty": "Ch\u01B0a c\xF3 contact n\xE0o g\u1EAFn v\u1EDBi t\xE0i kho\u1EA3n n\xE0y.",
    "co.people.singleThread": "Ch\u1EC9 m\u1ED9t contact \u2014 t\xE0i kho\u1EA3n n\xE0y ch\u1EC9 c\xF3 m\u1ED9t \u0111\u1EA7u m\u1ED1i",
    "co.people.consentGranted": "\u0110\u01B0\u1EE3c ph\xE9p li\xEAn h\u1EC7",
    "co.people.consentWithdrawn": "\u0110\xE3 r\xFAt l\u1EA1i",
    "co.people.consentUnknown": "Ch\u01B0a ghi nh\u1EADn ch\u1EA5p thu\u1EADn",
    "co.brief.title": "T\xE0i kho\u1EA3n n\xE0y, t\xF3m t\u1EAFt",
    "co.brief.unavailable": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c ph\u1EA7n nh\u1EADn \u0111\u1ECBnh v\u1EC1 t\xE0i kho\u1EA3n, n\xEAn \u0111\xE2y ch\u01B0a ph\u1EA3i to\xE0n c\u1EA3nh.",
    "co.brief.empty": "T\xE0i kho\u1EA3n n\xE0y c\xF2n qu\xE1 \xEDt d\u1EEF li\u1EC7u \u0111\u1EC3 r\xFAt ra \u0111\u01B0\u1EE3c \u0111i\u1EC1u g\xEC.",
    "co.brief.rewrite": "Vi\u1EBFt l\u1EA1i",
    "co.brief.rewriting": "\u0110ang vi\u1EBFt\u2026",
    "co.brief.by.model": "Do Margince vi\u1EBFt",
    "co.brief.by.deterministic": "T\u1ED5ng h\u1EE3p t\u1EEB d\u1EEF li\u1EC7u c\u1EE7a b\u1EA1n",
    "co.brief.generatedAt": "t\xEDnh \u0111\u1EBFn {when}",
    "co.growthFit.title": "Ho\u0323 co\u0301 gia\u0301 tri\u0323 gi\u0300 v\u01A1\u0301i ba\u0323n",
    "co.growthFit.unavailable": "Kh\xF4ng \u0111o\u0323c \u0111\u01B0\u01A1\u0323c \u0111a\u0301nh gia\u0301 na\u0300y. Th\xF4ng tin c\xF4ng ty kh\xF4ng thay \u0111\xF4\u0309i.",
    "co.growthFit.reassess": "\u0110a\u0301nh gia\u0301 la\u0323i",
    "co.growthFit.reassessing": "\u0110ang \u0111a\u0301nh gia\u0301\u2026",
    "co.growthFit.band.strong": "R\xE2\u0301t ph\xF9 h\u01A1\u0323p",
    "co.growthFit.dim.industryFit": "Ph\xF9 h\u1EE3p ng\xE0nh",
    "co.growthFit.dim.companySize": "Quy m\xF4 c\xF4ng ty",
    "co.growthFit.dim.transformationNeed": "Nhu c\u1EA7u chuy\u1EC3n \u0111\u1ED5i",
    "co.growthFit.dim.access": "Kh\u1EA3 n\u0103ng ti\u1EBFp c\u1EADn",
    "co.growthFit.band.moderate": "Ph\xF9 h\u01A1\u0323p v\u01B0\u0300a",
    "co.growthFit.band.weak": "I\u0301t ph\xF9 h\u01A1\u0323p",
    "co.growthFit.band.unknown": "Ch\u01B0a \u0111u\u0309 \u0111\xEA\u0309 k\xEA\u0301t lu\xE2\u0323n",
    "co.growthFit.completeness": "\u0110a\u0303 co\u0301 {present} tr\xEAn {expected} th\xF4ng tin c\xE2\u0300n thi\xEA\u0301t",
    "co.growthFit.missing": "Co\u0300n thi\xEA\u0301u: {inputs}.",
    "co.growthFit.capped": "Bi\u0323 gi\u01A1\u0301i ha\u0323n: {reason}.",
    "co.growthFit.nextStep": "Ti\xEA\u0301p theo: {step}.",
    "co.growthFit.positive": "\u0110i\xEA\u0300u u\u0309ng h\xF4\u0323",
    "co.growthFit.negative": "\u0110i\xEA\u0300u ph\u1EA3n \u0111\xF4\u0301i",
    "co.growthFit.whitespace": "Nh\u01B0\u0303ng th\u01B0\u0301 ho\u0323 ch\u01B0a mua cu\u0309a ba\u0323n",
    "co.growthFit.objections": "Nh\u01B0\u0303ng \u0111i\xEA\u0300u ho\u0323 co\u0301 th\xEA\u0309 pha\u0309n \u0111\xF4\u0301i",
    "co.growthFit.angle": "H\u01B0\u01A1\u0301ng ti\xEA\u0301p c\xE2\u0323n \u0111\xEA\u0300 xu\xE2\u0301t",
    "co.writeEmail": "Vi\u1EBFt email",
    "co.dossier.title": "C\xF4ng ty n\xE0y l\xE0 g\xEC",
    "co.dossier.unavailable": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c m\xF4 t\u1EA3 n\xE0y. Th\xF4ng tin c\xF4ng ty kh\xF4ng thay \u0111\u1ED5i.",
    "co.dossier.empty": "Ch\u01B0a ghi nh\u1EADn g\xEC v\u1EC1 c\xF4ng ty n\xE0y. H\xE3y \u0111\u1ECDc website c\u1EE7a h\u1ECD, ho\u1EB7c \u0111i\u1EC1n h\u1ED3 s\u01A1 b\xEAn d\u01B0\u1EDBi.",
    "co.dossier.stale": "\u0110\xE3 \u0111\u1ECDc h\u01A1n m\u1ED9t th\xE1ng tr\u01B0\u1EDBc",
    "co.dossier.rewrite": "Vi\u1EBFt l\u1EA1i",
    "co.dossier.rewriting": "\u0110ang vi\u1EBFt\u2026",
    "co.dossier.section.summary": "T\xF3m t\u1EAFt",
    "co.dossier.section.products_services": "H\u1ECD b\xE1n g\xEC",
    "co.dossier.section.markets": "\u1EDE \u0111\xE2u v\xE0 cho ai",
    "co.dossier.section.buying_center": "Ai quy\u1EBFt \u0111\u1ECBnh",
    "co.dossier.section.differentiation": "\u0110i\u1EC3m kh\xE1c bi\u1EC7t c\u1EE7a h\u1ECD",
    "co.dossier.section.firmographics": "Quy m\xF4, tu\u1ED5i \u0111\u1EDDi v\xE0 \u0111\u0103ng k\xFD",
    "co.evidence.unavailable": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c ch\u1EE9ng t\u1EEB n\xE0y. B\u1EA3n ghi kh\xF4ng thay \u0111\u1ED5i.",
    "co.evidence.producedBy": "\u0111\u01B0\u1EE3c ghi b\u1EDFi {who}",
    "co.evidence.retrievedAt": "\u0110\u1ECDc l\xFAc {when}",
    "co.evidence.verifiedAt": "\u0110\u01B0\u1EE3c ng\u01B0\u1EDDi x\xE1c nh\u1EADn l\xFAc {when}",
    "co.evidence.confidence": "M\xF4 h\xECnh ch\u1EAFc ch\u1EAFn {percent}%",
    "co.evidence.gaps": "Ch\u01B0a ghi nh\u1EADn: {fields}.",
    "co.evidence.kind.site_read": "\u0110\u1ECDc t\u1EEB website c\u1EE7a h\u1ECD",
    "co.evidence.kind.connector": "T\u1EEB h\u1EC7 th\u1ED1ng \u0111\xE3 k\u1EBFt n\u1ED1i",
    "co.evidence.kind.human": "Do m\u1ED9t ng\u01B0\u1EDDi nh\u1EADp",
    "co.evidence.kind.migration": "\u0110\u01B0\u1EE3c nh\u1EADp kh\u1EA9u",
    "co.evidence.kind.rule": "\u0110\u01B0\u1EE3c suy ra",
    "co.brief.cite.deal": "deal",
    "co.brief.cite.activity": "ho\u1EA1t \u0111\u1ED9ng",
    "co.brief.cite.person": "contact",
    "co.brief.cite.organization": "t\xE0i kho\u1EA3n",
    "co.brief.cite.fact": "d\u1EEF ki\u1EC7n",
    "co.brief.cite.profile_field": "tr\u01B0\u1EDDng h\u1ED3 s\u01A1",
    // Several sources of one kind that have no screen to open collapse into one
    // counted chip, rather than a run of identical labels.
    "co.brief.cite.deal.many": "{count} deal",
    "co.brief.cite.activity.many": "{count} ho\u1EA1t \u0111\u1ED9ng",
    "co.brief.cite.person.many": "{count} contact",
    "co.brief.cite.organization.many": "{count} t\xE0i kho\u1EA3n",
    "co.brief.cite.fact.many": "{count} d\u1EEF ki\u1EC7n",
    "co.brief.cite.profile_field.many": "{count} tr\u01B0\u1EDDng h\u1ED3 s\u01A1",
    "approval.kind.advance_deal": "Chuy\u1EC3n giai \u0111o\u1EA1n c\u1EE7a deal",
    "approval.kind.close_date_correction": "S\u1EEDa ng\xE0y ch\u1ED1t",
    "approval.kind.deal_follow_up": "Th\xEAm vi\u1EC7c theo d\xF5i cho deal",
    "approval.kind.promote_lead": "Chuy\u1EC3n \u0111\u1ED5i m\u1ED9t lead",
    "approval.kind.archive_record": "L\u01B0u tr\u1EEF m\u1ED9t b\u1EA3n ghi",
    "approval.kind.merge_records": "G\u1ED9p hai b\u1EA3n ghi",
    "approval.kind.share_record": "Chia s\u1EBB m\u1ED9t b\u1EA3n ghi",
    "approval.kind.update_record": "C\u1EADp nh\u1EADt m\u1ED9t b\u1EA3n ghi",
    "approval.kind.create_record": "T\u1EA1o m\u1ED9t b\u1EA3n ghi",
    "approval.kind.send_email": "G\u1EEDi m\u1ED9t email",
    "approval.kind.book_meeting": "\u0110\u1EB7t m\u1ED9t l\u1ECBch h\u1ECDp",
    "approval.kind.send_offer": "G\u1EEDi m\u1ED9t b\xE1o gi\xE1",
    "approval.kind.quota_release": "Cho t\xE1c nh\xE2n ti\u1EBFp t\u1EE5c",
    "approval.kind.coldstart": "\u0110i\u1EC1n th\xF4ng tin c\xF4ng ty m\u1EDBi",
    "approval.kind.enrich": "B\u1ED5 sung th\xF4ng tin t\u1EEB web",
    "approval.kind.deepread": "\u0110\u1ECDc website c\xF4ng ty",
    "approval.kind.linkedin_match": "\u0110\u1ED1i chi\u1EBFu LinkedIn",
    "approval.kind.site_lead": "Th\xEAm ng\u01B0\u1EDDi t\xECm th\u1EA5y tr\xEAn website",
    "approval.kind.capture_counterparty": "Th\xEAm ng\u01B0\u1EDDi t\u1EEB email c\u1EE7a b\u1EA1n",
    "approval.kind.org_name_promotion": "\u0110\u1ED5i t\xEAn m\u1ED9t c\xF4ng ty",
    "approval.kind.lifecycle_change": "Giai \u0111o\u1EA1n c\xF4ng ty",
    "approval.kind.fx_rate_proposal": "L\xE0m m\u1EDBi t\u1EF7 gi\xE1",
    "approval.kind.ai_model_rate_proposal": "L\xE0m m\u1EDBi gi\xE1 m\xF4 h\xECnh",
    "co.assistant.title": "H\u1ECFi v\u1EC1 t\xE0i kho\u1EA3n n\xE0y",
    "co.assistant.aiTag": "C\xF3 AI h\u1ED7 tr\u1EE3",
    "co.decisions.open": "Xem {count} m\u1EE5c \u0111ang ch\u1EDD",
    "co.decisions.title": "Quy\u1EBFt \u0111\u1ECBnh \u0111ang ch\u1EDD",
    "co.decisions.group": "{count} \xD7 {kind}",
    "co.decisions.empty": "\u1EDE \u0111\xE2y kh\xF4ng c\xF3 g\xEC \u0111ang ch\u1EDD quy\u1EBFt \u0111\u1ECBnh.",
    "co.ask.title": "H\u1ECFi Margince",
    "co.ask.q.whats_open": "\u1EDE \u0111\xE2y \u0111ang m\u1EDF nh\u1EEFng g\xEC?",
    "co.ask.q.meeting_prep": "Chu\u1EA9n b\u1ECB cho t\xF4i m\u1ED9t cu\u1ED9c h\u1ECDp",
    "co.ask.q.whats_changed": "G\u1EA7n \u0111\xE2y c\xF3 g\xEC thay \u0111\u1ED5i?",
    "co.ask.nothing": "Kh\xF4ng c\xF3 g\xEC b\u1EA1n xem \u0111\u01B0\u1EE3c \u1EDF \u0111\xE2y tr\u1EA3 l\u1EDDi \u0111\u01B0\u1EE3c c\xE2u \u0111\xF3.",
    "co.ask.failed": "Kh\xF4ng tr\u1EA3 l\u1EDDi \u0111\u01B0\u1EE3c c\xE2u h\u1ECFi \u0111\xF3 \u2014 h\xE3y th\u1EED l\u1EA1i.",
    "co.suggest.title": "\u0110\xE1ng l\xE0m ti\u1EBFp theo",
    "co.suggest.kind.no_reply": "Ch\u01B0a c\xF3 h\u1ED3i \u0111\xE1p",
    "co.suggest.kind.stalled_deal": "Deal \u0111\xECnh tr\u1EC7",
    "co.suggest.kind.no_next_step": "Ch\u01B0a c\xF3 g\xEC l\xEAn l\u1ECBch",
    "co.suggest.kind.lifecycle_conflict": "B\u1EA3n ghi m\xE2u thu\u1EABn",
    "co.suggest.more": "C\xF2n {count} m\u1EE5c kh\xF4ng hi\u1EC7n \u1EDF \u0111\xE2y.",
    "co.suggest.dismiss": "\u0110\u1EC3 sau",
    "co.suggest.dismissFailed": "Kh\xF4ng b\u1ECF qua \u0111\u01B0\u1EE3c m\u1EE5c n\xE0y \u2014 m\u1EE5c \u0111\xF3 v\u1EABn hi\u1EC3n th\u1ECB v\u1EDBi b\u1EA1n",
    "co.suggest.viewTasks": "Xem c\xF4ng vi\u1EC7c",
    "co.suggest.commitment.overdueCount": "{count} qu\xE1 h\u1EA1n",
    "co.suggest.commitment.openCount": "{count} \u0111ang m\u1EDF",
    "co.suggest.commitment.overdueAtLeast": "{count}+ qu\xE1 h\u1EA1n",
    "co.suggest.commitment.openAtLeast": "{count}+ \u0111ang m\u1EDF",
    "co.deals.title": "Deal",
    "co.deals.empty": "Kh\xF4ng c\xF3 deal n\xE0o \u0111ang m\u1EDF tr\xEAn t\xE0i kho\u1EA3n n\xE0y.",
    "co.deals.wonLifetime": "\u0110\xE3 th\u1EAFng \u0111\u1EBFn nay",
    "co.deals.lostCount": "{count} \u0111\xE3 thua",
    "co.deals.noStage": "Ch\u01B0a c\xF3 giai \u0111o\u1EA1n",
    "co.commercial.title": "Th\u01B0\u01A1ng m\u1EA1i",
    "co.commercial.lostFigure": "Deal \u0111\xE3 thua",
    "co.commercial.allDeals": "T\u1EA5t c\u1EA3 deal",
    "co.commercial.truncated": "T\xE0i kho\u1EA3n n\xE0y c\xF3 nhi\u1EC1u deal \u0111ang m\u1EDF h\u01A1n s\u1ED1 hi\u1EC3n th\u1ECB \u1EDF \u0111\xE2y. M\u1EDF T\u1EA5t c\u1EA3 deal \u0111\u1EC3 xem ph\u1EA7n c\xF2n l\u1EA1i.",
    "co.connections.title": "K\u1EBFt n\u1ED1i",
    "co.connections.empty": "Ch\u01B0a c\xF3 g\xEC li\xEAn k\u1EBFt v\u1EDBi t\xE0i kho\u1EA3n n\xE0y.",
    "co.connections.ourSide": "B\xEAn m\xECnh",
    "co.connections.theirSide": "B\xEAn t\xE0i kho\u1EA3n n\xE0y",
    "co.connections.expand": "Xem l\u1EDBn h\u01A1n",
    "co.connections.collapse": "\u0110\xF3ng",
    "co.connections.introPath": "\u0110\u01B0\u1EDDng ti\u1EBFp c\u1EADn",
    "co.connections.more": "C\xF2n {count} m\u1EE5c kh\xF4ng hi\u1EC7n \u1EDF \u0111\xE2y.",
    "co.connections.withheld": "B\u1ECB \u1EA9n v\u1EDBi b\u1EA1n: {groups}",
    "co.connections.rel.employment": "l\xE0m vi\u1EC7c \u1EDF \u0111\xE2y",
    "co.connections.rel.has_deal": "deal \u0111ang m\u1EDF",
    "co.connections.rel.deal_stakeholder": "b\xEAn li\xEAn quan c\u1EE7a m\u1ED9t deal",
    "co.connections.rel.parent": "c\xF4ng ty m\u1EB9",
    "co.connections.rel.child": "c\xF4ng ty con",
    "co.connections.rel.partner_of.counterparty": "\u0111\u1ED1i t\xE1c c\u1EE7a t\xE0i kho\u1EA3n n\xE0y",
    "co.connections.rel.partner_of.owner": "t\xE0i kho\u1EA3n n\xE0y l\xE0 \u0111\u1ED1i t\xE1c c\u1EE7a h\u1ECD",
    "co.connections.rel.referred_by.counterparty": "\u0111\xE3 gi\u1EDBi thi\u1EC7u t\xE0i kho\u1EA3n n\xE0y",
    "co.connections.rel.referred_by.owner": "\u0111\u01B0\u1EE3c t\xE0i kho\u1EA3n n\xE0y gi\u1EDBi thi\u1EC7u",
    "co.connections.rel.co_sell_with": "b\xE1n chung",
    "co.connections.rel.owns": "ph\u1EE5 tr\xE1ch t\xE0i kho\u1EA3n n\xE0y",
    "co.connections.rel.in_contact_with": "\u0111ang li\xEAn h\u1EC7",
    "co.connections.noSignal": "ch\u01B0a c\xF3 t\xEDn hi\u1EC7u",
    "linkedinImport.title": "K\u1EBFt n\u1ED1i LinkedIn",
    "linkedinImport.sub": "Nh\u1EADp b\u1EA3n xu\u1EA5t c\u1EE7a ch\xEDnh b\u1EA1n \u0111\u1EC3 bi\u1EBFt \u0111\u1ED9i c\u1EE7a b\u1EA1n \u0111\xE3 quen nh\u1EEFng ai",
    "linkedinImport.explainer": "LinkedIn cho b\u1EA1n t\u1EC7p Connections.csv trong Settings \u2192 Data privacy \u2192 Get a copy of your data. T\u1EA3i t\u1EC7p \u0111\xF3 l\xEAn \u0111\xE2y s\u1EBD cho th\u1EA5y ai trong \u0111\u1ED9i c\u1EE7a b\u1EA1n \u0111\xE3 quen ng\u01B0\u1EDDi n\xE0o \u1EDF m\u1ED9t t\xE0i kho\u1EA3n. C\xE1c k\u1EBFt n\u1ED1i KH\xD4NG tr\u1EDF th\xE0nh contact: ch\xFAng kh\xF4ng bao gi\u1EDD xu\u1EA5t hi\u1EC7n trong t\xECm ki\u1EBFm, danh s\xE1ch hay trang contact, v\xE0 kh\xF4ng ai vi\u1EBFt th\u01B0 hay g\u1EEDi email cho h\u1ECD \u0111\u01B0\u1EE3c.",
    "linkedinImport.profileLabel": "URL h\u1ED3 s\u01A1 LinkedIn c\u1EE7a b\u1EA1n",
    "linkedinImport.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "linkedinImport.saveProfile": "L\u01B0u h\u1ED3 s\u01A1",
    "linkedinImport.connectedNote": "\u0110\xE3 k\u1EBFt n\u1ED1i. C\xE1c k\u1EBFt n\u1ED1i nh\u1EADp v\xE0o \u0111\u01B0\u1EE3c quy v\u1EC1 h\u1ED3 s\u01A1 n\xE0y, nh\u1EDD \u0111\xF3 CRM n\xF3i \u0111\u01B0\u1EE3c \u0111\u1ED3ng nghi\u1EC7p n\xE0o quen ng\u01B0\u1EDDi \u0111\xF3, ch\u1EE9 kh\xF4ng ph\u1EA3i \u201Cc\xF4ng ty\u201D quen.",
    "linkedinImport.notConnectedNote": "Ch\u01B0a k\u1EBFt n\u1ED1i. Th\xEAm URL h\u1ED3 s\u01A1 c\u1EE7a b\u1EA1n s\u1EBD quy m\u1ECDi k\u1EBFt n\u1ED1i b\u1EA1n nh\u1EADp v\xE0o v\u1EC1 \u0111\xFAng t\xEAn b\u1EA1n.",
    "linkedinImport.whichFile": "T\u1EC7p b\u1EA1n c\u1EA7n l\xE0 Connections.csv \u2014 kho l\u01B0u tr\u1EEF xu\u1EA5t ra c\xF2n c\u1EA3 ch\u1EE5c t\u1EC7p kh\xE1c.",
    "linkedinImport.choose": "Ch\u1ECDn t\u1EC7p Connections.csv",
    "linkedinImport.noMatchesYet": "Ch\u01B0a c\xF3 k\u1EBFt qu\u1EA3 kh\u1EDBp n\xE0o, \u0111i\u1EC1u n\xE0y l\xE0 b\xECnh th\u01B0\u1EDDng v\u1EDBi m\u1ED9t t\u1ED5 ch\u1EE9c m\u1EDBi: c\xE1c k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n \u0111\u01B0\u1EE3c \u0111\u1ED1i chi\u1EBFu v\u1EDBi nh\u1EEFng contact m\xE0 CRM \u0111\xE3 bi\u1EBFt, v\xE0 s\u1ED1 \u0111\xF3 t\u0103ng d\u1EA7n khi th\u01B0 c\u1EE7a b\u1EA1n \u0111\u01B0\u1EE3c \u0111\u1ECDc. Vi\u1EC7c n\xE0y ch\u1EA1y l\u1EA1i m\u1ED7i gi\u1EDD, n\xEAn k\u1EBFt qu\u1EA3 kh\u1EDBp s\u1EBD xu\u1EA5t hi\u1EC7n khi CRM \u0111\u1EA7y d\u1EA7n l\xEAn.",
    "linkedinImport.working": "\u0110ang \u0111\u1ECDc b\u1EA3n xu\u1EA5t c\u1EE7a b\u1EA1n\u2026",
    "linkedinImport.imported": "K\u1EBFt n\u1ED1i \u0111\xE3 nh\u1EADp",
    "linkedinImport.confirmed": "\u0110\xE3 kh\u1EDBp v\u1EDBi m\u1ED9t contact",
    "linkedinImport.suggested": "\u0110ang ch\u1EDD b\u1EA1n x\xE1c nh\u1EADn",
    // The review queue and the reach table (ADR-0078 §2.1b).
    "linkedinReach.title": "M\u1EA1ng l\u01B0\u1EDBi c\u1EE7a b\u1EA1n v\u01B0\u01A1n t\u1EDBi \u0111\xE2u",
    "linkedinReach.sub": "C\xE1c t\xE0i kho\u1EA3n \u0111\xE3 c\xF3 trong h\u1ED3 s\u01A1 m\xE0 b\u1EA1n \u0111\xE3 quen ai \u0111\xF3, nhi\u1EC1u k\u1EBFt n\u1ED1i nh\u1EA5t l\xEAn tr\u01B0\u1EDBc.",
    "linkedinReach.empty": "Ch\u01B0a ai trong s\u1ED1 k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n l\xE0m vi\u1EC7c t\u1EA1i m\u1ED9t t\xE0i kho\u1EA3n \u0111\xE3 c\xF3 trong h\u1ED3 s\u01A1.",
    "linkedinReach.allUnresolved": "C\u1EA3 {unresolved} k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n \u0111\u1EC1u l\xE0m vi\u1EC7c \u1EDF n\u01A1i ch\u01B0a c\xF3 trong h\u1ED3 s\u01A1 t\xE0i kho\u1EA3n.",
    "linkedinReach.account": "T\xE0i kho\u1EA3n",
    "linkedinReach.connections": "B\u1EA1n quen",
    "linkedinReach.onFile": "\u0110\xE3 l\xE0 contact",
    "linkedinReach.onFileOf": "{onFile} tr\xEAn {total}",
    "linkedinReach.footnote": "\u0110ang hi\u1EC7n {shown} tr\xEAn {total} t\xE0i kho\u1EA3n. {unresolved} k\u1EBFt n\u1ED1i l\xE0m vi\u1EC7c \u1EDF n\u01A1i ch\u01B0a c\xF3 trong h\u1ED3 s\u01A1 t\xE0i kho\u1EA3n.",
    "linkedinImport.skipped": "S\u1ED1 d\xF2ng b\u1ECF qua (kh\xF4ng c\xF3 t\xEAn d\xF9ng \u0111\u01B0\u1EE3c)",
    "co.connections.group.contacts": "contact",
    "co.connections.group.deals": "deal",
    "co.connections.group.intro_path": "l\u1EDDi gi\u1EDBi thi\u1EC7u qua ng\u01B0\u1EDDi quen",
    "co.connections.group.our_side": "ai b\xEAn m\xECnh c\xF3 k\u1EBFt n\u1ED1i",
    "co.signals.title": "T\xEDn hi\u1EC7u",
    "co.signals.empty": "Kh\xF4ng c\xF3 t\xEDn hi\u1EC7u n\xE0o \u0111ang m\u1EDF tr\xEAn t\xE0i kho\u1EA3n n\xE0y.",
    "co.chronology.label": "Hi\u1EC7n g\xEC tr\xEAn timeline",
    "co.chronology.activities": "Ho\u1EA1t \u0111\u1ED9ng",
    "co.chronology.changes": "Thay \u0111\u1ED5i",
    "co.chronology.all": "T\u1EA5t c\u1EA3",
    "co.chronology.changesEmpty": "Ch\u01B0a tr\u01B0\u1EDDng n\xE0o c\u1EE7a b\u1EA3n ghi n\xE0y thay \u0111\u1ED5i k\u1EC3 t\u1EEB khi \u0111\u01B0\u1EE3c t\u1EA1o.",
    "co.chronology.allEmpty": "Ch\u01B0a c\xF3 g\xEC x\u1EA3y ra tr\xEAn t\xE0i kho\u1EA3n n\xE0y.",
    "co.chronology.truncated": "C\xE1c m\u1EE5c c\u0169 h\u01A1n kh\xF4ng hi\u1EC7n \u1EDF \u0111\xE2y \u2014 c\u1EA3 hai lo\u1EA1i \u0111\u1EC1u nhi\u1EC1u h\u01A1n m\u1EE9c m\xE0n h\xECnh n\xE0y s\u1EAFp x\u1EBFp n\u1ED5i. H\xE3y ch\u1ECDn Ho\u1EA1t \u0111\u1ED9ng ho\u1EB7c Thay \u0111\u1ED5i \u0111\u1EC3 \u0111\u1ECDc ng\u01B0\u1EE3c xa h\u01A1n.",
    "co.chronology.truncatedActivities": "T\xE0i kho\u1EA3n n\xE0y c\xF3 nhi\u1EC1u ho\u1EA1t \u0111\u1ED9ng h\u01A1n s\u1EE9c ch\u1EE9a \u1EDF \u0111\xE2y. Ch\u1EC9 nh\u1EEFng ho\u1EA1t \u0111\u1ED9ng m\u1EDBi nh\u1EA5t \u0111\u01B0\u1EE3c li\u1EC7t k\xEA.",
    "timeline.sent": "\u0110\xE3 g\u1EEDi",
    "timeline.received": "\u0110\xE3 nh\u1EADn",
    "timeline.textMore": "\u0110\u1ECDc",
    "timeline.textLess": "Thu g\u1ECDn",
    "co.profileField.display_name": "T\xEAn c\xF4ng ty",
    "co.profileField.offer_summary": "H\u1ECD b\xE1n g\xEC",
    "co.profileField.icp": "H\u1ECD b\xE1n cho ai",
    "co.profileField.buying_center": "Ai quy\u1EBFt \u0111\u1ECBnh b\xEAn h\u1ECD",
    "co.profileField.value_proposition": "H\u1ECD h\u1EE9a h\u1EB9n \u0111i\u1EC1u g\xEC",
    "co.profileField.usp": "H\u1ECD kh\xE1c bi\u1EC7t \u1EDF \u0111\xE2u",
    "co.profileField.customer_pains": "V\u1EA5n \u0111\u1EC1 h\u1ECD gi\u1EA3i quy\u1EBFt",
    "co.profileField.desired_outcomes": "K\u1EBFt qu\u1EA3 h\u1ECD h\u1EE9a h\u1EB9n",
    "co.profileField.buying_intents": "\u0110i\u1EC1u g\xEC th\xFAc \u0111\u1EA9y quy\u1EBFt \u0111\u1ECBnh mua",
    "co.profileField.common_objections": "Ph\u1EA3n \u0111\u1ED1i h\u1ECD th\u01B0\u1EDDng g\u1EB7p",
    "co.profileField.sales_motion": "H\u1ECD b\xE1n nh\u01B0 th\u1EBF n\xE0o",
    "co.profileField.legal_name": "T\xEAn ph\xE1p l\xFD \u0111\xE3 \u0111\u0103ng k\xFD",
    "co.profileField.registered_address": "\u0110\u1ECBa ch\u1EC9 \u0111\u0103ng k\xFD",
    "co.profileField.register_vat": "S\u1ED1 \u0111\u0103ng k\xFD / m\xE3 s\u1ED1 thu\u1EBF",
    "co.profileField.industry": "Ng\xE0nh",
    "co.profileField.history": "L\u1ECBch s\u1EED",
    "co.profile.title": "H\u1ED3 s\u01A1 c\xF4ng ty",
    "co.reach.window": "T\xECnh tr\u1EA1ng li\xEAn h\u1EC7 trong 90 ng\xE0y qua",
    "co.reach.answered": "\u0110\xE3 h\u1ED3i \u0111\xE1p",
    "co.reach.silent": "Ch\u01B0a c\xF3 h\u1ED3i \u0111\xE1p",
    "co.reach.untried": "Ch\u01B0a ti\u1EBFp c\u1EADn",
    "co.role.set": "\u0110\u1EB7t vai tr\xF2",
    "co.role.setOn": "{name} gi\u1EEF vai tr\xF2 g\xEC trong deal n\xE0y?",
    "co.role.explain": "Ng\u01B0\u1EDDi \u1EE7ng h\u1ED9 s\u1EBD l\xEAn ti\u1EBFng cho b\u1EA1n khi b\u1EA1n kh\xF4ng c\xF3 m\u1EB7t. Ng\u01B0\u1EDDi quy\u1EBFt \u0111\u1ECBnh ng\xE2n s\xE1ch l\xE0 ng\u01B0\u1EDDi k\xFD. Ch\u1EC9 khi n\xEAu t\xEAn \u0111\u01B0\u1EE3c c\u1EA3 hai th\xEC m\u1ED9t danh s\xE1ch contact m\u1EDBi th\xE0nh b\u1EE9c tranh c\u1EE7a quy\u1EBFt \u0111\u1ECBnh.",
    "co.role.onDeal": "Trong deal n\xE0o",
    "co.role.role": "Vai tr\xF2",
    "co.role.champion": "ng\u01B0\u1EDDi \u1EE7ng h\u1ED9",
    "co.role.economic_buyer": "ng\u01B0\u1EDDi quy\u1EBFt \u0111\u1ECBnh ng\xE2n s\xE1ch",
    "co.role.blocker": "ng\u01B0\u1EDDi c\u1EA3n tr\u1EDF",
    "co.role.influencer": "ng\u01B0\u1EDDi t\xE1c \u0111\u1ED9ng",
    "co.role.user": "ng\u01B0\u1EDDi d\xF9ng cu\u1ED1i",
    "co.people.missing": "Deal \u0111ang m\u1EDF ch\u01B0a n\xEAu t\xEAn {roles} n\xE0o \u2014 h\xE3y \u0111\u1EB7t vai tr\xF2 \u0111\xF3 cho \u0111\xFAng contact.",
    "co.people.untriedHint": "{count} ng\u01B0\u1EDDi \u1EDF \u0111\xE2y ch\u01B0a t\u1EEBng \u0111\u01B0\u1EE3c ti\u1EBFp c\u1EADn.",
    "co.people.untriedHintOne": "M\u1ED9t ng\u01B0\u1EDDi \u1EDF \u0111\xE2y ch\u01B0a t\u1EEBng \u0111\u01B0\u1EE3c ti\u1EBFp c\u1EADn.",
    "co.evidence.extractedUnconfirmed": "AI tr\xEDch xu\u1EA5t \xB7 ch\u01B0a x\xE1c nh\u1EADn",
    "co.evidence.previous": "Nh\u1EADn \u0111\u1ECBnh tr\u01B0\u1EDBc",
    "co.evidence.next": "Nh\u1EADn \u0111\u1ECBnh sau",
    "co.evidence.title": "Ngu\u1ED3n c\u1EE7a th\xF4ng tin n\xE0y",
    "co.relationships.title": "Ng\u01B0\u1EDDi v\xE0 c\xF4ng ty \u0111\xE3 li\xEAn k\u1EBFt",
    "co.tools.title": "D\u1EEF li\u1EC7u & c\xF4ng c\u1EE5",
    "co.prep.title": "Tr\u01B0\u1EDBc khi b\u1EA1n n\xF3i chuy\u1EC7n v\u1EDBi h\u1ECD",
    "co.prep.sparse": "T\xE0i kho\u1EA3n n\xE0y g\u1EA7n nh\u01B0 ch\u01B0a c\xF3 l\u1ECBch s\u1EED, n\xEAn ch\u01B0a c\xF3 g\xEC \u0111\u1EC3 chu\u1EA9n b\u1ECB.",
    "co.prep.withheld": "M\u1ED9t s\u1ED1 ph\u1EA7n c\u1EE7a t\xE0i kho\u1EA3n n\xE0y b\u1ECB \u1EA9n v\u1EDBi b\u1EA1n, n\xEAn nh\u1EADn \u0111\u1ECBnh n\xE0y ch\u01B0a \u0111\u1EA7y \u0111\u1EE7.",
    "co.read.lastTouch": "L\u1EA7n li\xEAn h\u1EC7 g\u1EA7n nh\u1EA5t c\xE1ch \u0111\xE2y {days} ng\xE0y.",
    "co.read.lastTouchOne": "L\u1EA7n li\xEAn h\u1EC7 g\u1EA7n nh\u1EA5t l\xE0 h\xF4m qua.",
    "co.read.neverTouched": "Ch\u01B0a ai b\xEAn m\xECnh t\u1EEBng li\xEAn h\u1EC7 v\u1EDBi b\u1EA5t k\u1EF3 ai \u1EDF t\xE0i kho\u1EA3n n\xE0y.",
    "co.read.newActivityOne": "M\u1ED9t m\u1EE5c m\u1EDBi k\u1EC3 t\u1EEB l\u1EA7n b\u1EA1n xem g\u1EA7n nh\u1EA5t.",
    "co.read.newActivityMany": "{count} m\u1EE5c m\u1EDBi k\u1EC3 t\u1EEB l\u1EA7n b\u1EA1n xem g\u1EA7n nh\u1EA5t.",
    "co.read.dealMovedOne": "M\u1ED9t deal \u0111\xE3 \u0111\u1ED5i giai \u0111o\u1EA1n k\u1EC3 t\u1EEB l\u1EA7n b\u1EA1n xem g\u1EA7n nh\u1EA5t.",
    "co.read.dealMovedMany": "{count} deal \u0111\xE3 \u0111\u1ED5i giai \u0111o\u1EA1n k\u1EC3 t\u1EEB l\u1EA7n b\u1EA1n xem g\u1EA7n nh\u1EA5t.",
    "co.read.unansweredOne": "B\u1EA1n \u0111\xE3 vi\u1EBFt cho m\u1ED9t contact \u1EDF \u0111\xE2y trong {days} ng\xE0y qua m\xE0 ch\u01B0a c\xF3 h\u1ED3i \u0111\xE1p.",
    "co.read.unansweredMany": "B\u1EA1n \u0111\xE3 vi\u1EBFt cho {count} contact \u1EDF \u0111\xE2y trong {days} ng\xE0y qua m\xE0 ch\u01B0a ai h\u1ED3i \u0111\xE1p.",
    "co.read.noContacts": "B\u1EA1n ch\u01B0a quen ai \u1EDF t\xE0i kho\u1EA3n n\xE0y.",
    "co.read.singleThread": "Ch\u1EC9 {name} c\xF3 email, cu\u1ED9c g\u1ECDi hay cu\u1ED9c h\u1ECDp \u0111\u01B0\u1EE3c ghi nh\u1EADn trong {days} ng\xE0y qua.",
    "co.read.oneContact": "{name} l\xE0 \u0111\u01B0\u1EDDng ti\u1EBFp c\u1EADn duy nh\u1EA5t c\u1EE7a b\u1EA1n v\xE0o t\xE0i kho\u1EA3n n\xE0y.",
    "co.read.noChampion.one": "Deal \u0111ang m\u1EDF ch\u01B0a n\xEAu t\xEAn ng\u01B0\u1EDDi \u1EE7ng h\u1ED9 n\xE0o.",
    "co.read.noChampion.other": "Kh\xF4ng deal \u0111ang m\u1EDF n\xE0o n\xEAu t\xEAn ng\u01B0\u1EDDi \u1EE7ng h\u1ED9.",
    "co.read.stalled": "{name} \u0111\xE3 \u0111\xECnh tr\u1EC7.",
    "co.read.noOpenDeal": "Kh\xF4ng c\xF3 deal n\xE0o \u0111ang m\u1EDF, v\xE0 \u1EDF \u0111\xE2y c\u0169ng ch\u01B0a th\u1EAFng \u0111\u01B0\u1EE3c g\xEC.",
    "co.read.noOpenDealCustomer": "Hi\u1EC7n kh\xF4ng c\xF3 deal n\xE0o \u0111ang m\u1EDF, d\xF9 t\xE0i kho\u1EA3n n\xE0y \u0111\xE3 t\u1EEBng mua.",
    "co.read.overdueOne": "Qu\xE1 h\u1EA1n: {subject}",
    "co.read.overdueMany": "{count} cam k\u1EBFt \u1EDF \u0111\xE2y \u0111\xE3 qu\xE1 h\u1EA1n.",
    "co.read.noNextStep": "T\xE0i kho\u1EA3n n\xE0y ch\u01B0a c\xF3 b\u01B0\u1EDBc ti\u1EBFp theo n\xE0o \u0111\u01B0\u1EE3c l\xEAn l\u1ECBch.",
    "co.factField.founded_year": "Th\xE0nh l\u1EADp",
    "co.factField.employee_range": "Nh\xE2n s\u1EF1",
    "co.factField.phone": "\u0110i\u1EC7n tho\u1EA1i",
    "co.factField.contact_email": "Email li\xEAn h\u1EC7",
    "co.factField.location": "\u0110\u1ECBa \u0111i\u1EC3m",
    "co.factField.service": "D\u1ECBch v\u1EE5",
    "co.factField.product": "S\u1EA3n ph\u1EA9m",
    "co.factField.capability": "N\u0103ng l\u1EF1c",
    "co.factField.served_industry": "Ph\u1EE5c v\u1EE5",
    "co.factField.company_size": "Quy m\xF4",
    "co.factField.geography": "Khu v\u1EF1c",
    "co.factField.language": "Ng\xF4n ng\u1EEF",
    "co.factField.certification": "Ch\u1EE9ng nh\u1EADn",
    "co.factField.partner": "\u0110\u1ED1i t\xE1c",
    "co.factField.named_customer": "Kh\xE1ch h\xE0ng",
    "co.factField.technology": "C\xF4ng ngh\u1EC7",
    "co.factField.quantified_outcome": "K\u1EBFt qu\u1EA3",
    "co.facts.showAll": "Hi\u1EC7n t\u1EA5t c\u1EA3 {count}",
    "co.facts.showLess": "Hi\u1EC7n b\u1EDBt",
    "co.facts.title": "D\u1EEF ki\u1EC7n nhanh",
    "co.tags.lists": "Danh s\xE1ch",
    "co.tags.tags": "Tag",
    "co.tags.noLists": "Kh\xF4ng thu\u1ED9c danh s\xE1ch n\xE0o.",
    "co.tags.noTags": "Ch\u01B0a g\u1EAFn tag n\xE0o.",
    "co.deal.new": "Deal m\u1EDBi",
    "co.tags.apply": "Th\xEAm tag",
    "co.tags.pick": "T\xEAn tag",
    "co.lists.add": "Th\xEAm v\xE0o danh s\xE1ch",
    "co.lists.pick": "T\xEAn danh s\xE1ch",
    "co.recent.title": "Ho\u1EA1t \u0111\u1ED9ng g\u1EA7n \u0111\xE2y",
    "co.recent.empty": "Ch\u01B0a ghi nh\u1EADn trao \u0111\u1ED5i n\xE0o.",
    "co.recent.viewHistory": "Xem l\u1ECBch s\u1EED",
    "co.tags.title": "Danh s\xE1ch & tag",
    "co.tags.empty": "Kh\xF4ng thu\u1ED9c danh s\xE1ch n\xE0o v\xE0 ch\u01B0a g\u1EAFn tag n\xE0o.",
    "co.timeline.filterKind": "L\u1ECDc theo lo\u1EA1i",
    "co.timeline.filterAll": "M\u1ECDi lo\u1EA1i",
    "co.timeline.filterPerson": "L\u1ECDc theo ng\u01B0\u1EDDi",
    "co.timeline.allPeople": "M\u1ECDi ng\u01B0\u1EDDi",
    "co.timeline.via": "Li\xEAn quan",
    "co.timeline.empty": "Ch\u01B0a ghi nh\u1EADn g\xEC tr\xEAn t\xE0i kho\u1EA3n n\xE0y.",
    "co.overlayFallback": "T\xE0i kho\u1EA3n n\xE0y \u0111\u01B0\u1EE3c ph\u1EE5c v\u1EE5 t\u1EEB h\u1EC7 th\u1ED1ng ghi nh\u1EADn \u0111\xE3 k\u1EBFt n\u1ED1i, n\xEAn m\xE0n h\xECnh c\xF4ng ty kh\xF4ng \u0111\u01B0\u1EE3c d\u1EF1ng \u1EDF \u0111\xE2y. H\xE3y m\u1EDF b\xEAn h\u1EC7 th\u1ED1ng \u0111\xF3 \u0111\u1EC3 xem to\xE0n c\u1EA3nh.",
    "org.firmographics": "Th\xF4ng tin doanh nghi\u1EC7p",
    "org.domains": "T\xEAn mi\u1EC1n",
    "org.firmographicsEmpty": "Ch\u01B0a \u0111\u1ECDc \u0111\u01B0\u1EE3c g\xEC \u2014 c\xE1c tr\u01B0\u1EDDng h\u1ED3 s\u01A1 c\xF3 c\u0103n c\u1EE9 s\u1EBD hi\u1EC7n \u1EDF \u0111\xE2y khi m\u1ED9t l\u1EA7n \u0111\u1ECDc website x\xE1c nh\u1EADn ch\xFAng.",
    "org.facts": "D\u1EEF ki\u1EC7n \u0111\u1ECDc t\u1EEB website",
    "org.factCategory.company": "C\xF4ng ty",
    "org.factCategory.offering": "S\u1EA3n ph\u1EA9m d\u1ECBch v\u1EE5",
    "org.factCategory.market": "Th\u1ECB tr\u01B0\u1EDDng",
    "org.factCategory.signal": "T\xEDn hi\u1EC7u",
    "lead.score": "\u0110i\u1EC3m",
    "lead.status": "Tr\u1EA1ng th\xE1i",
    "lead.segregated": "lead n\u1EB1m t\xE1ch kh\u1ECFi m\u1EA1ng l\u01B0\u1EDBi contact cho \u0111\u1EBFn khi \u0111\u01B0\u1EE3c chuy\u1EC3n \u0111\u1ED5i",
    "lead.promote": "Chuy\u1EC3n th\xE0nh contact",
    "lead.promoteIneligible": "c\u1EA7n c\xF3 email v\xE0 tr\u1EA1ng th\xE1i \u0111ang m\u1EDF",
    "lead.filterStatus": "Tr\u1EA1ng th\xE1i",
    "lead.filterStatusAll": "T\u1EA5t c\u1EA3 tr\u1EA1ng th\xE1i",
    "lead.statusNew": "M\u1EDBi",
    "lead.statusWorking": "\u0110ang x\u1EED l\xFD",
    "lead.statusPromoted": "\u0110\xE3 chuy\u1EC3n \u0111\u1ED5i",
    "lead.statusDisqualified": "\u0110\xE3 lo\u1EA1i",
    "lead.disqualified": "\u0110\xE3 lo\u1EA1i",
    "lead.status.new": "M\u1EDBi",
    "lead.status.working": "\u0110ang x\u1EED l\xFD",
    "lead.setStatus": "Tr\u1EA1ng th\xE1i",
    "lead.explainScore": "Gi\u1EA3i th\xEDch \u0111i\u1EC3m n\xE0y",
    "lead.scoreOverridden": "Ng\u01B0\u1EDDi ghi \u0111\xE8: {reason}",
    "lead.machineScore": "\u0110i\u1EC3m m\xE1y ch\u1EA5m l\xE0 {score}",
    "lead.overrideScore": "Ghi \u0111\xE8 \u0111i\u1EC3m",
    "lead.clearOverride": "Xo\xE1 ghi \u0111\xE8",
    "lead.overrideReason": "L\xFD do",
    "lead.machineComputed": "\u0110i\u1EC3m do m\xE1y t\xEDnh to\xE1n",
    "lead.owner": "Ph\u1EE5 tr\xE1ch: {owner}",
    "lead.ownerYou": "b\u1EA1n",
    "lead.overriddenBadge": "\u0111\xE3 ghi \u0111\xE8",
    "lead.unassigned": "Ch\u01B0a giao",
    "lead.assignToMe": "Giao cho t\xF4i",
    "lead.saveOverride": "L\u01B0u ghi \u0111\xE8",
    "lead.overrideScoreValue": "\u0110i\u1EC3m",
    "lead.promoteDialog": "Chuy\u1EC3n th\xE0nh contact",
    "lead.trigger": "C\u0103n c\u1EE9 chuy\u1EC3n \u0111\u1ED5i",
    "lead.trigger.inboundReply": "C\xF3 ph\u1EA3n h\u1ED3i \u0111\u1EBFn",
    "lead.trigger.meetingBooked": "\u0110\xE3 \u0111\u1EB7t l\u1ECBch h\u1ECDp",
    "lead.trigger.meetingHeld": "\u0110\xE3 h\u1ECDp",
    "lead.trigger.humanQualify": "Ng\u01B0\u1EDDi x\xE1c nh\u1EADn \u0111\u1EE7 \u0111i\u1EC1u ki\u1EC7n",
    "lead.evidenceNote": "Ghi ch\xFA b\u1EB1ng ch\u1EE9ng (kh\xF4ng b\u1EAFt bu\u1ED9c)",
    "lead.promoteConfirm": "Chuy\u1EC3n \u0111\u1ED5i",
    "deals.viewBoard": "B\u1EA3ng",
    "deals.viewTable": "B\u1EA3ng bi\u1EC3u",
    "deals.amount": "Gi\xE1 tr\u1ECB",
    "deals.lastSignal": "T\xEDn hi\u1EC7u g\u1EA7n nh\u1EA5t",
    "deals.lastSignalNone": "ch\u01B0a c\xF3 t\xEDn hi\u1EC7u",
    "deals.stage": "Giai \u0111o\u1EA1n",
    "deals.close": "D\u1EF1 ki\u1EBFn ch\u1ED1t",
    "deals.confirmAdvance": "Chuy\u1EC3n sang {stage}?",
    "deals.confirmTerminal": "Thao t\xE1c n\xE0y ch\u1ED1t deal \u1EDF tr\u1EA1ng th\xE1i {status}. H\xE3y x\xE1c nh\u1EADn tr\u01B0\u1EDBc \u2014 ch\u01B0a c\xF3 g\xEC x\u1EA3y ra cho \u0111\u1EBFn khi b\u1EA1n x\xE1c nh\u1EADn.",
    "deals.lostReason": "L\xFD do thua",
    "deals.confirm": "X\xE1c nh\u1EADn",
    "deals.cancel": "Hu\u1EF7",
    "deals.advanced": "\u0110\xE3 chuy\u1EC3n sang {stage}",
    "deal.pendingApprovals": "\u0110ang ch\u1EDD b\u1EA1n x\xE1c nh\u1EADn",
    "deal.stakeholders": "B\xEAn li\xEAn quan",
    "deal.edit": "S\u1EEDa deal",
    "deal.ownerKeep": "Gi\u1EEF ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch hi\u1EC7n t\u1EA1i",
    "deal.ownerMe": "Giao cho t\xF4i",
    "deal.ownerUnassign": "B\u1ECF giao",
    "deal.partnerOrg": "T\u1ED5 ch\u1EE9c \u0111\u1ED1i t\xE1c",
    "deal.forecastCategory": "Nh\xF3m d\u1EF1 b\xE1o",
    "deal.waitUntil": "Ch\u1EDD \u0111\u1EBFn",
    "deal.fxBase": "G\u1ED1c {value} \xB7 t\u1EF7 gi\xE1 {rate} t\xEDnh \u0111\u1EBFn {date}",
    "deal.archive": "L\u01B0u tr\u1EEF deal",
    "deal.archiveConfirm": "L\u01B0u tr\u1EEF s\u1EBD \u0111\u01B0a deal n\xE0y ra kh\u1ECFi pipeline \u0111ang ho\u1EA1t \u0111\u1ED9ng. Kh\xF4ng th\u1EC3 ho\xE0n t\xE1c t\u1EEB giao di\u1EC7n.",
    "deal.reopen": "M\u1EDF l\u1EA1i",
    "deal.reopenPick": "Chuy\u1EC3n deal n\xE0y v\u1EC1 m\u1ED9t giai \u0111o\u1EA1n \u0111ang m\u1EDF",
    "deal.reopenConfirm": "M\u1EDF l\u1EA1i",
    "deal.fcCommit": "Cam k\u1EBFt",
    "deal.fcBestCase": "Kh\u1EA3 quan nh\u1EA5t",
    "deal.fcPipeline": "Pipeline",
    "deal.fcOmitted": "Lo\u1EA1i tr\u1EEB",
    "deals.pipeline": "Pipeline",
    "deals.filterStalled": "Ch\u1EC9 deal \u0111\xECnh tr\u1EC7",
    "deals.filterOwnerMe": "Deal c\u1EE7a t\xF4i",
    "deals.filterPartnerSourced": "Do \u0111\u1ED1i t\xE1c mang v\u1EC1",
    "deals.filterStageAll": "M\u1ECDi giai \u0111o\u1EA1n",
    "deals.filterOrgAll": "M\u1ECDi c\xF4ng ty",
    "deals.filterStalledAll": "M\u1ECDi deal",
    "deals.filterOwnerAll": "M\u1ECDi ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch",
    "deals.filterPartnerAll": "M\u1ECDi ngu\u1ED3n",
    "deals.sortNewest": "M\u1EDBi nh\u1EA5t",
    "deals.sortClose": "Ng\xE0y ch\u1ED1t",
    "deals.sortAmount": "L\u1EDBn nh\u1EA5t",
    "deals.unit": "deal",
    "deals.capped": "\u0110ang hi\u1EC3n th\u1ECB c\xE1c deal \u0111\xE3 t\u1EA3i. H\xE3y thu h\u1EB9p danh s\xE1ch \u0111\u1EC3 xem ph\u1EA7n c\xF2n l\u1EA1i.",
    "deal.offers": "B\xE1o gi\xE1",
    "deal.newOffer": "B\xE1o gi\xE1 m\u1EDBi",
    "deal.offerNumber": "S\u1ED1 b\xE1o gi\xE1",
    "deal.offerRevision": "B\u1EA3n",
    "deal.offersEmpty": "Ch\u01B0a c\xF3 b\xE1o gi\xE1",
    "offer.revision": "B\u1EA3n {revision}",
    "offer.backToDeal": "Quay l\u1EA1i deal",
    "offer.totals": "T\u1ED5ng",
    "offer.net": "Tr\u01B0\u1EDBc thu\u1EBF",
    "offer.tax": "Thu\u1EBF",
    "offer.gross": "Sau thu\u1EBF",
    "offer.edit": "S\u1EEDa ph\u1EA7n \u0111\u1EA7u",
    "offer.currency": "Ti\u1EC1n t\u1EC7",
    "offer.buyerOrg": "T\u1ED5 ch\u1EE9c mua",
    "offer.buyerOrgConfirm": "T\u1ED5 ch\u1EE9c mua: {name}",
    "offer.template": "M\u1EABu",
    "offer.validUntil": "Hi\u1EC7u l\u1EF1c \u0111\u1EBFn",
    "offer.introText": "L\u1EDDi m\u1EDF \u0111\u1EA7u",
    "offer.termsText": "\u0110i\u1EC1u kho\u1EA3n",
    "offer.lines": "C\xE1c d\xF2ng h\xE0ng",
    "offer.addLine": "Th\xEAm d\xF2ng",
    "offer.position": "STT",
    "offer.description": "M\xF4 t\u1EA3",
    "offer.unit": "\u0110\u01A1n v\u1ECB",
    "offer.quantity": "S\u1ED1 l\u01B0\u1EE3ng",
    "offer.unitPrice": "\u0110\u01A1n gi\xE1",
    "offer.discountPct": "Chi\u1EBFt kh\u1EA5u %",
    "offer.taxRate": "Thu\u1EBF %",
    "offer.lineTotal": "Th\xE0nh ti\u1EC1n",
    "offer.unpriced": "ch\u01B0a c\xF3 gi\xE1 \u2014 kh\xF4ng t\xEDnh v\xE0o t\u1ED5ng",
    "offer.removeLine": "G\u1EE1",
    "offer.pickProduct": "Ch\u1ECDn s\u1EA3n ph\u1EA9m",
    "offer.pickProductConfirm": "S\u1EA3n ph\u1EA9m: {name}",
    "offer.send": "G\u1EEDi",
    "offer.sendConfirm": "G\u1EEDi b\xE1o gi\xE1 n\xE0y cho b\xEAn mua?",
    "offer.sendBody": "B\xE1o gi\xE1 s\u1EBD th\xE0nh ch\u1EC9 \u0111\u1ECDc cho \u0111\u1EBFn khi b\xEAn mua ph\u1EA3n h\u1ED3i.",
    "offer.accept": "Ch\u1EA5p nh\u1EADn",
    "offer.acceptConfirm": "\u0110\xE1nh d\u1EA5u b\xE1o gi\xE1 n\xE0y l\xE0 \u0111\xE3 ch\u1EA5p nh\u1EADn?",
    "offer.acceptBody": "Gi\xE1 tr\u1ECB v\xE0 ti\u1EC1n t\u1EC7 c\u1EE7a deal s\u1EBD \u0111\u01B0\u1EE3c c\u1EADp nh\u1EADt cho kh\u1EDBp b\xE1o gi\xE1 n\xE0y.",
    "offer.reject": "T\u1EEB ch\u1ED1i",
    "offer.rejectConfirm": "\u0110\xE1nh d\u1EA5u b\xE1o gi\xE1 n\xE0y l\xE0 \u0111\xE3 t\u1EEB ch\u1ED1i?",
    "offer.rejectReason": "L\xFD do (kh\xF4ng b\u1EAFt bu\u1ED9c)",
    "offer.regenerate": "T\u1EA1o l\u1EA1i b\u1EA3n m\u1EDBi",
    "offer.aiDisclosureTitle": "C\xF4ng b\u1ED1 c\xF3 AI h\u1ED7 tr\u1EE3",
    "offer.diffAdded": "\u0110\xE3 th\xEAm {count} d\xF2ng",
    "offer.diffRemoved": "\u0110\xE3 g\u1EE1 {count} d\xF2ng",
    "offer.diffChanged": "\u0110\xE3 \u0111\u1ED5i {count} d\xF2ng",
    "offer.renderPdf": "T\u1EA1o PDF",
    "offer.viewPdf": "Xem PDF",
    "offer.pdfUnavailable": "B\u1EA3n tri\u1EC3n khai n\xE0y kh\xF4ng t\u1EA1o \u0111\u01B0\u1EE3c PDF.",
    "inbox.sub": "m\u1ECDi th\u1EE9 \u0111ang ch\u1EDD duy\u1EC7t, \u0111\u1EE3i b\u1EA1n quy\u1EBFt \u2014 kh\xF4ng g\xEC ch\u1EA1y n\u1EBFu thi\u1EBFu quy\u1EBFt \u0111\u1ECBnh \u0111\xF3",
    "inbox.expires": "h\u1EBFt h\u1EA1n {at}",
    "inbox.viaTool": "qua {verb}",
    "inbox.approveEdited": "Duy\u1EC7t b\u1EA3n \u0111\xE3 s\u1EEDa",
    "inbox.reject": "T\u1EEB ch\u1ED1i",
    "inbox.tab.pending": "\u0110ang ch\u1EDD",
    "inbox.tab.decided": "\u0110\xE3 quy\u1EBFt",
    "inbox.rejectReason": "L\xFD do",
    "inbox.rejectReasonHint": "Ng\u01B0\u1EDDi m\xE0 m\u1EE5c n\xE0y \u0111\u01B0\u1EE3c x\u1EBFp ch\u1EDD duy\u1EC7t cho s\u1EBD th\u1EA5y l\xFD do n\xE0y.",
    "inbox.tokenTitle": "Token ph\xEA duy\u1EC7t",
    "inbox.tokenOnce": "Sao ch\xE9p ngay \u2014 token n\xE0y ch\u1EC9 hi\u1EC3n th\u1ECB m\u1ED9t l\u1EA7n.",
    "inbox.copy": "Sao ch\xE9p",
    "inbox.copied": "\u0110\xE3 sao ch\xE9p",
    "inbox.tokenDone": "Xong",
    "inbox.dismiss": "B\u1ECF qua",
    "inbox.versionSkew": "B\u1EA3n ghi \u0111\xE3 thay \u0111\u1ED5i k\u1EC3 t\u1EEB khi \u0111\u01B0\u1EE3c x\u1EBFp ch\u1EDD duy\u1EC7t \u2014 h\xE3y x\u1EBFp l\u1EA1i tr\u01B0\u1EDBc khi quy\u1EBFt \u0111\u1ECBnh.",
    "inbox.reRead": "\u0110\u1ECDc l\u1EA1i",
    "inbox.alreadyDecided": "\u0110\xE3 quy\u1EBFt r\u1ED3i \u2014 kh\xF4ng c\xF2n g\xEC \u0111\u1EC3 l\xE0m \u1EDF \u0111\xE2y.",
    "inbox.expired": "\u0110\xE3 h\u1EBFt h\u1EA1n",
    "inbox.expiresIn": "h\u1EBFt h\u1EA1n sau {countdown}",
    "inbox.detail": "Chi ti\u1EBFt ph\xEA duy\u1EC7t",
    "inbox.status.approved": "\u0110\xE3 duy\u1EC7t",
    "inbox.status.rejected": "\u0110\xE3 t\u1EEB ch\u1ED1i",
    "inbox.status.expired": "\u0110\xE3 h\u1EBFt h\u1EA1n",
    "home.brief": "T\xF3m t\u1EAFt bu\u1ED5i s\xE1ng",
    "home.sub": "x\u1EBFp h\u1EA1ng t\u1EEB t\xEDn hi\u1EC7u tr\u1EF1c ti\u1EBFp \u2014 vi\u1EC7c ch\u1EDD x\xE1c nh\u1EADn l\xEAn tr\u01B0\u1EDBc",
    "home.staged": "\u0110ang ch\u1EDD b\u1EA1n",
    "home.stalled": "Deal \u0111\xECnh tr\u1EC7",
    "home.queue": "Vi\u1EC7c h\xF4m nay",
    "home.asOf": "t\xEDnh \u0111\u1EBFn {at}",
    "home.refresh": "L\xE0m m\u1EDBi t\xF3m t\u1EAFt",
    "home.refreshing": "\u0110ang x\u1EBFp h\u1EA1ng\u2026",
    "home.generate": "T\u1EA1o b\u1EA3n t\xF3m t\u1EAFt \u0111\u1EA7u ti\xEAn",
    "home.noneTitle": "Ch\u01B0a c\xF3 b\u1EA3n t\xF3m t\u1EAFt",
    "home.noneBody": "T\xF3m t\u1EAFt bu\u1ED5i s\xE1ng x\u1EBFp h\u1EA1ng nh\u1EEFng deal \u0111\xE1ng d\xE0nh gi\u1EDD \u0111\u1EA7u ti\xEAn \u2014 kh\u1EA3 n\u0103ng th\u1EAFng, doanh thu, th\u1EDDi \u0111i\u1EC3m, \u0111\xE0 ti\u1EBFn v\xE0 \u0111\u1ED9 th\xE2n thi\u1EBFt, m\u1ED7i y\u1EBFu t\u1ED1 k\xE8m b\u1EB1ng ch\u1EE9ng c\u1EE7a n\xF3. H\xE3y t\u1EA1o l\u1EA7n ch\u1EA1y \u0111\u1EA7u ti\xEAn khi b\u1EA1n \u0111\xE3 c\xF3 deal \u0111ang m\u1EDF.",
    "home.honestShort": "Ch\u1EC9 {count} deal v\u01B0\u1EE3t ng\u01B0\u1EE1ng \u2014 danh s\xE1ch kh\xF4ng bao gi\u1EDD \u0111\u01B0\u1EE3c \u0111\u1ED9n th\xEAm.",
    "home.overflow": "{shown} trong {count} deal \u0111\u1EA1t ng\u01B0\u1EE1ng \u2014 ph\u1EA7n \u0111\u1EA7u ng\u1EAFn g\u1ECDn v\xE0 trung th\u1EF1c.",
    "home.quietRun": "S\xE1ng nay kh\xF4ng c\xF3 g\xEC v\u01B0\u1EE3t ng\u01B0\u1EE1ng. Kh\xF4ng b\u1ECBa ra vi\u1EC7c g\u1EA5p \u2014 h\xE3y t\u1EADn h\u01B0\u1EDFng s\u1EF1 y\xEAn t\u0129nh.",
    "home.act": "\u0110\xE1nh d\u1EA5u xong",
    "home.dismiss": "B\u1ECF qua",
    "home.actedState": "\u0111\xE3 x\u1EED l\xFD",
    "home.dismissedState": "\u0111\xE3 b\u1ECF qua",
    "home.why": "V\xEC sao x\u1EBFp h\u1EA1ng n\xE0y",
    "home.evidence": "{count} d\xF2ng b\u1EB1ng ch\u1EE9ng",
    "home.evidenceOne": "1 d\xF2ng b\u1EB1ng ch\u1EE9ng",
    "home.score": "\u0111i\u1EC3m {pct}%",
    "home.openDeal": "M\u1EDF deal",
    "home.factorWinnability": "Kh\u1EA3 n\u0103ng th\u1EAFng",
    "home.factorRevenue": "Doanh thu",
    "home.factorTiming": "Th\u1EDDi \u0111i\u1EC3m",
    "home.factorMomentum": "\u0110\xE0 ti\u1EBFn",
    "home.factorWarmth": "\u0110\u1ED9 th\xE2n thi\u1EBFt",
    "home.digest": "Thu th\u1EADp qua \u0111\xEAm",
    "home.digestFor": "t\u1ED5ng h\u1EE3p ng\xE0y {date}",
    "home.digestSynced": "Email \u0111\xE3 \u0111\u1ED3ng b\u1ED9",
    "home.digestPeople": "Ng\u01B0\u1EDDi \u0111\xE3 t\u1EA1o",
    "home.digestOrgs": "C\xF4ng ty \u0111\xE3 t\u1EA1o",
    "home.digestApprovals": "Ph\xEA duy\u1EC7t \u0111ang ch\u1EDD",
    "home.digestDedupe": "Tr\xF9ng l\u1EB7p c\u1EA7n r\xE0",
    "home.digestClassify": "Ph\xE2n lo\u1EA1i qua \u0111\xEAm: {commitments} cam k\u1EBFt \xB7 {meetings} cu\u1ED9c h\u1ECDp \xB7 {noise} nhi\u1EC5u",
    "enrich.title": "\u0110\u1ECDc t\u1EEB website",
    "enrich.sub": "c\xF3 b\u1EB1ng ch\u1EE9ng m\u1EDBi \u0111i\u1EC1n, kh\xF4ng th\xEC b\u1ECF tr\u1ED1ng \u2014 ch\u1EC9 \u0111i\u1EC1n v\xE0o \xF4 c\xF2n tr\u1ED1ng, v\xE0 ch\u1EC9 sau khi b\u1EA1n duy\u1EC7t",
    "enrich.cta": "\u0110\u1ECDc ngay",
    "enrich.reading": "\u0110ang \u0111\u1ECDc\u2026",
    "enrich.staged": "\u0110ang ch\u1EDD duy\u1EC7t \u2014 ch\u01B0a ghi g\xEC. H\xE3y ch\u1EA5p nh\u1EADn trong h\u1ED9p ph\xEA duy\u1EC7t; ch\u1EC9 nh\u1EEFng \xF4 c\xF2n tr\u1ED1ng m\u1EDBi \u0111\u01B0\u1EE3c \u0111i\u1EC1n.",
    "enrich.toInbox": "M\u1EDF h\u1ED9p ph\xEA duy\u1EC7t",
    "enrich.from": "\u0111\u1ECDc t\u1EEB {url}",
    "deepread.title": "\u0110\u1ECDc to\xE0n b\u1ED9 website",
    "deepread.sub": "\u0110\u1ECDc t\u1ED1i \u0111a 12 trang tr\xEAn website c\u1EE7a c\xF4ng ty. Nh\u1EEFng g\xEC t\xECm \u0111\u01B0\u1EE3c s\u1EBD ch\u1EDD b\u1EA1n r\xE0 so\xE1t \u2014 kh\xF4ng g\xEC \u0111\u01B0\u1EE3c ghi cho \u0111\u1EBFn khi b\u1EA1n ch\u1EA5p nh\u1EADn.",
    "deepread.cta": "\u0110\u1ECDc to\xE0n b\u1ED9 website",
    "deepread.starting": "\u0110ang b\u1EAFt \u0111\u1EA7u\u2026",
    "deepread.unavailable": "M\xE1y ch\u1EE7 n\xE0y ch\u01B0a c\u1EA5u h\xECnh vi\u1EC7c \u0111\u1ECDc website.",
    "deepread.statusQueued": "\u0110\xE3 x\u1EBFp h\xE0ng",
    "deepread.statusDeferred": "\u0110ang ch\u1EDD h\u1EA1n m\u1EE9c AI",
    "deepread.statusRunning": "\u0110ang \u0111\u1ECDc\u2026",
    "deepread.statusDone": "Xong",
    "deepread.statusPartial": "D\u1EEBng s\u1EDBm",
    "deepread.statusFailed": "Th\u1EA5t b\u1EA1i",
    "deepread.statusCancelled": "\u0110\xE3 hu\u1EF7",
    "deepread.resumesAt": "T\u1EF1 ch\u1EA1y ti\u1EBFp {when}.",
    "deepread.pagesSoFar.one": "\u0110\xE3 \u0111\u1ECDc {count} trang",
    "deepread.pagesSoFar.other": "\u0110\xE3 \u0111\u1ECDc {count} trang",
    "deepread.stoppedEarly": "D\u1EEBng s\u1EDBm: {reason}",
    "deepread.stopBudget": "h\u1EA1n m\u1EE9c m\xF4 h\xECnh",
    "deepread.stopPageCap": "gi\u1EDBi h\u1EA1n s\u1ED1 trang",
    "deepread.stopByteCap": "gi\u1EDBi h\u1EA1n dung l\u01B0\u1EE3ng",
    "deepread.stopDeadline": "h\u1EBFt th\u1EDDi h\u1EA1n",
    "deepread.factCount.one": "{count} d\u1EEF ki\u1EC7n c\xF3 b\u1EB1ng ch\u1EE9ng \u0111ang ch\u1EDD duy\u1EC7t",
    "deepread.factCount.other": "{count} d\u1EEF ki\u1EC7n c\xF3 b\u1EB1ng ch\u1EE9ng \u0111ang ch\u1EDD duy\u1EC7t",
    "deepread.pagesRead": "S\u1ED1 trang \u0111\xE3 \u0111\u1ECDc",
    "deepread.skippedPages": "S\u1ED1 trang b\u1ECF qua",
    "deepread.skipRobots": "robots.txt",
    "deepread.skipOffDomain": "ngo\xE0i t\xEAn mi\u1EC1n",
    "deepread.skipPageCap": "gi\u1EDBi h\u1EA1n s\u1ED1 trang",
    "deepread.skipByteCap": "gi\u1EDBi h\u1EA1n dung l\u01B0\u1EE3ng",
    "deepread.skipUnreadable": "kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "deepread.proposals": "{count} \u0111\u1EC1 xu\u1EA5t \u0111ang ch\u1EDD b\u1EA1n r\xE0 so\xE1t",
    "deepread.proposalsOne": "1 \u0111\u1EC1 xu\u1EA5t \u0111ang ch\u1EDD b\u1EA1n r\xE0 so\xE1t",
    "deepread.kindHome": "Trang ch\u1EE7",
    "deepread.kindImpressum": "Th\xF4ng tin ph\xE1p l\xFD",
    "deepread.kindAbout": "Gi\u1EDBi thi\u1EC7u",
    "deepread.kindTeam": "\u0110\u1ED9i ng\u0169",
    "deepread.kindServices": "D\u1ECBch v\u1EE5",
    "deepread.kindProducts": "S\u1EA3n ph\u1EA9m",
    "deepread.kindContact": "Li\xEAn h\u1EC7",
    "deepread.kindOther": "Kh\xE1c",
    "create.cancel": "Hu\u1EF7",
    "create.multiselect.required": "B\u1EAFt bu\u1ED9c \u2014 ch\u1ECDn \xEDt nh\u1EA5t m\u1ED9t.",
    "create.save": "T\u1EA1o",
    "create.saving": "\u0110ang t\u1EA1o\u2026",
    "create.contact": "Contact m\u1EDBi",
    "create.company": "C\xF4ng ty m\u1EDBi",
    "create.lead": "Lead m\u1EDBi",
    "create.deal": "Deal m\u1EDBi",
    "create.fullName": "H\u1ECD v\xE0 t\xEAn",
    "create.firstName": "T\xEAn",
    "create.lastName": "H\u1ECD",
    "create.personTitle": "Ch\u1EE9c danh",
    "create.email": "Email",
    "create.phone": "\u0110i\u1EC7n tho\u1EA1i",
    "create.linkedin": "LinkedIn",
    "create.linkedinUrl": "\u0110\u01B0\u1EDDng d\u1EABn LinkedIn",
    "create.candidateOrgKey": "Kho\xE1 t\u1ED5 ch\u1EE9c d\u1EF1 ki\u1EBFn",
    "create.displayName": "T\xEAn c\xF4ng ty",
    "create.legalName": "T\xEAn ph\xE1p l\xFD",
    "create.industry": "Ng\xE0nh",
    "create.sizeBand": "Quy m\xF4 c\xF4ng ty",
    "create.addressLine1": "S\u1ED1 nh\xE0 v\xE0 t\xEAn \u0111\u01B0\u1EDDng",
    "create.addressLine2": "\u0110\u1ECBa ch\u1EC9 b\u1ED5 sung",
    "create.city": "Th\xE0nh ph\u1ED1",
    "create.region": "T\u1EC9nh / v\xF9ng",
    "create.postalCode": "M\xE3 b\u01B0u ch\xEDnh",
    "create.country": "Qu\u1ED1c gia (ISO-3166, v\xED d\u1EE5 DE)",
    "create.domain": "T\xEAn mi\u1EC1n ch\xEDnh",
    "create.companyName": "C\xF4ng ty",
    "create.dealName": "T\xEAn deal",
    "create.amount": "Gi\xE1 tr\u1ECB",
    "create.currency": "Ti\u1EC1n t\u1EC7",
    "create.stage": "Giai \u0111o\u1EA1n",
    "create.organization": "C\xF4ng ty",
    "create.expectedClose": "D\u1EF1 ki\u1EBFn ch\u1ED1t",
    "field.unset": "Ch\u01B0a \u0111\u1EB7t",
    "field.addEmail": "Th\xEAm email",
    "field.addPhone": "Th\xEAm \u0111i\u1EC7n tho\u1EA1i",
    "field.addDomain": "Th\xEAm t\xEAn mi\u1EC1n",
    "field.addLegalName": "Th\xEAm t\xEAn ph\xE1p l\xFD",
    "field.addIndustry": "Th\xEAm ng\xE0nh",
    "field.addLinkedinUrl": "Th\xEAm URL LinkedIn",
    "field.domain": "T\xEAn mi\u1EC1n",
    "field.domainRequired": "Kh\xF4ng th\u1EC3 x\xF3a t\xEAn mi\u1EC1n t\u1EA1i \u0111\xE2y \u2014 h\xE3y d\xF9ng tr\xECnh ch\u1EC9nh s\u1EEDa \u0111\u1EA7y \u0111\u1EE7 \u0111\u1EC3 x\xF3a.",
    "field.emailType": "Lo\u1EA1i",
    "field.emailWork": "C\xF4ng vi\u1EC7c",
    "field.emailPersonal": "C\xE1 nh\xE2n",
    "field.emailOther": "Kh\xE1c",
    "field.phoneType": "Lo\u1EA1i",
    "field.phoneWork": "C\xF4ng vi\u1EC7c",
    "field.phoneMobile": "Di \u0111\u1ED9ng",
    "field.phoneHome": "Nh\xE0 ri\xEAng",
    "field.phoneOther": "Kh\xE1c",
    "field.primary": "Ch\xEDnh",
    "field.removeRow": "G\u1EE1",
    "field.yes": "C\xF3",
    "field.no": "Kh\xF4ng",
    "dedupe.viewExisting": "Xem b\u1EA3n ghi hi\u1EC7n c\xF3",
    "today.title": "H\xF4m nay \u1EDF t\xE0i kho\u1EA3n n\xE0y",
    "today.loading": "\u0110ang \u0111\u1ECDc t\xE0i kho\u1EA3n\u2026",
    "today.failed": "Kh\xF4ng th\u1EC3 t\u1ED5ng h\u1EE3p ph\u1EA7n n\xE0y. Ph\u1EA7n c\xF2n l\u1EA1i c\u1EE7a trang v\u1EABn hi\u1EC3n th\u1ECB nh\u1EEFng g\xEC \u0111\u1ECDc \u0111\u01B0\u1EE3c.",
    "today.quiet": "H\xF4m nay \u1EDF \u0111\xE2y kh\xF4ng c\xF3 vi\u1EC7c g\xEC c\u1EA7n b\u1EA1n.",
    "today.withheld": "\u1EA8n v\u1EDBi b\u1EA1n: {sections}. Danh s\xE1ch n\xE0y \u0111\u01B0\u1EE3c t\u1ED5ng h\u1EE3p m\xE0 kh\xF4ng c\xF3 ch\xFAng.",
    "today.nature.fact": "S\u1EF1 ki\u1EC7n",
    "today.nature.assessment": "\u0110\xE1nh gi\xE1",
    "today.nature.recommendation": "\u0110\u1EC1 xu\u1EA5t",
    "today.source.nextSteps": "c\xF4ng vi\u1EC7c \u0111ang m\u1EDF",
    "today.source.nextMeeting": "l\u1ECBch",
    "today.source.deals": "deal",
    "today.task.overdue": "\u0110\xE3 \u0111\u1EBFn h\u1EA1n {when}",
    "today.task.due": "H\u1EA1n {when}",
    "today.task.undated": "Ch\u01B0a \u0111\u1EB7t ng\xE0y",
    "today.task.open": "M\u1EDF c\xF4ng vi\u1EC7c",
    "today.meeting.headline": "{subject} \u2014 {when}",
    "today.meeting.withWhen": "V\u1EDBi {who} \xB7 {when}",
    "today.meeting.prepare": "Chu\u1EA9n b\u1ECB cu\u1ED9c h\u1ECDp",
    "today.source.people": "c\xE1c li\xEAn h\u1EC7",
    "today.source.standing": "ph\xEDa n\xE0o c\u1EA7n h\xE0nh \u0111\u1ED9ng v\xE0 c\xE1c t\xEDn hi\u1EC7u",
    "today.source.activities": "nh\u1EEFng g\xEC \u0111\xE3 trao \u0111\u1ED5i",
    "today.commitment.overdueAtLeast": "{count}+ qu\xE1 h\u1EA1n",
    "today.commitment.openAtLeast": "{count}+ \u0111ang m\u1EDF",
    "today.route.ofThoseShown": "trong s\u1ED1 li\xEAn h\u1EC7 \u0111ang hi\u1EC3n th\u1ECB",
    "today.tile.signal": "\u0110\xE1ng l\u01B0u \xFD",
    "today.tile.commitment": "Cam k\u1EBFt k\u1EBF ti\u1EBFp",
    "today.tile.meeting": "Cu\u1ED9c h\u1ECDp k\u1EBF ti\u1EBFp",
    "today.tile.route": "\u0110\u01B0\u1EDDng ti\u1EBFp c\u1EADn t\u1ED1t nh\u1EA5t",
    "today.tile.lastInteraction": "Trao \u0111\u1ED5i g\u1EA7n nh\u1EA5t",
    "today.tile.risk": "R\u1EE7i ro",
    "today.commitment.overdueCount": "{count} qu\xE1 h\u1EA1n",
    "today.commitment.openCount": "{count} \u0111ang m\u1EDF",
    "today.commitment.due": "\u0110\u1EBFn h\u1EA1n {when}",
    "today.commitment.overdue": "Qu\xE1 h\u1EA1n t\u1EEB {when}",
    "today.commitment.undated": "Ch\u01B0a c\xF3 h\u1EA1n",
    "today.route.headline": "{colleague} \u2192 {contact}",
    "today.route.remainder": "{count} \u0111\u1ED3ng nghi\u1EC7p kh\xE1c t\u1EEBng trao \u0111\u1ED5i v\u1EDBi h\u1ECD",
    "today.draft.to": "So\u1EA1n th\u01B0 theo d\xF5i g\u1EEDi {name}",
    "today.draft.act": "So\u1EA1n th\u1EA3o",
    "evidence.confirm": "X\xE1c nh\u1EADn",
    "evidence.correct": "S\u1EEDa",
    "evidence.save": "L\u01B0u",
    "evidence.saving": "\u0110ang l\u01B0u\u2026",
    "evidence.cancel": "Hu\u1EF7",
    "evidence.correctedValue": "Gi\xE1 tr\u1ECB \u0111\xE3 s\u1EEDa",
    "evidence.confirmedAt": "\u0110\u01B0\u1EE3c m\u1ED9t ng\u01B0\u1EDDi x\xE1c nh\u1EADn {when}",
    "evidence.humanSet": "Do m\u1ED9t ng\u01B0\u1EDDi \u0111\u1EB7t",
    "co.routes.untried": "Ch\u01B0a th\u1EED \u2014 ch\u01B0a ai \u1EDF \u0111\xE2y li\xEAn h\u1EC7",
    "co.routes.more": "+{count} ng\u01B0\u1EDDi n\u1EEFa",
    "acctCoverage.open": "So s\xE1nh m\u1EE9c ph\u1EE7",
    "acctCoverage.title": "Ai \u0111ang ph\u1EE7 t\xE0i kho\u1EA3n n\xE0y",
    "acctCoverage.contact": "Li\xEAn h\u1EC7",
    "acctCoverage.findContact": "T\xECm li\xEAn h\u1EC7",
    "acctCoverage.untried": "Ch\u01B0a th\u1EED",
    "acctCoverage.noMatch": "Kh\xF4ng c\xF3 li\xEAn h\u1EC7 n\xE0o kh\u1EDBp.",
    "acctCoverage.columnCap": "\u0110ang hi\u1EC3n th\u1ECB {cap} \u0111\u1ED3ng nghi\u1EC7p \u2014 b\u1ECF ch\u1ECDn m\u1ED9t ng\u01B0\u1EDDi \u0111\u1EC3 th\xEAm ng\u01B0\u1EDDi kh\xE1c.",
    "acctCoverage.partial": "L\u01B0\u1EDBi n\xE0y d\u1EF1ng t\u1EEB m\u1ED9t l\u1EA7n \u0111\u1ECDc ch\u01B0a \u0111\u1EA7y \u0111\u1EE7, n\xEAn \xF4 tr\u1ED1ng c\xF3 th\u1EC3 ngh\u0129a l\xE0 l\u1EA7n \u0111\u1ECDc b\u1ECB c\u1EAFt ng\u1EAFn ch\u1EE9 kh\xF4ng ph\u1EA3i ch\u01B0a ai th\u1EED.",
    "acctCoverage.noneButPartial": "Kh\xF4ng c\xF3 ai \u0111\u01B0\u1EE3c tr\u1EA3 v\u1EC1, nh\u01B0ng l\u1EA7n \u0111\u1ECDc \u0111\xE3 b\u1ECB gi\u1EDBi h\u1EA1n \u2014 \u0111\xE2y kh\xF4ng ph\u1EA3i kh\u1EB3ng \u0111\u1ECBnh r\u1EB1ng kh\xF4ng ai ph\u1EE7 t\xE0i kho\u1EA3n n\xE0y.",
    "acctCoverage.noneAtAll": "\u1EDE \u0111\xE2y ch\u01B0a ai trao \u0111\u1ED5i tin nh\u1EAFn v\u1EDBi b\u1EA5t k\u1EF3 ai t\u1EA1i c\xF4ng ty n\xE0y.",
    "docs.title": "T\xE0i li\u1EC7u",
    "docs.empty": "Ch\u01B0a c\xF3 t\xE0i li\u1EC7u n\xE0o cho t\xE0i kho\u1EA3n n\xE0y.",
    "docs.noneInCategory": "Kh\xF4ng c\xF3 t\xE0i li\u1EC7u lo\u1EA1i \u0111\xF3 cho t\xE0i kho\u1EA3n n\xE0y.",
    "docs.pinned": "\u0110\xE3 ghim",
    "docs.download": "T\u1EA3i xu\u1ED1ng",
    "docs.scanning": "\u0110ang qu\xE9t \u2014 ch\u01B0a t\u1EA3i xu\u1ED1ng \u0111\u01B0\u1EE3c",
    "docs.blocked": "B\u1ECB tr\xECnh qu\xE9t ch\u1EB7n",
    "docs.category.all": "T\u1EA5t c\u1EA3",
    "docs.category.contract": "H\u1EE3p \u0111\u1ED3ng",
    "docs.category.offer": "B\xE1o gi\xE1",
    "docs.category.legal": "Ph\xE1p l\xFD",
    "docs.category.email": "T\u1EC7p \u0111\xEDnh k\xE8m email",
    "docs.category.other": "Kh\xE1c",
    "docs.state.draft": "B\u1EA3n nh\xE1p",
    "docs.state.current": "Hi\u1EC7n h\xE0nh",
    "docs.state.final": "B\u1EA3n cu\u1ED1i",
    "docs.state.superseded": "\u0110\xE3 thay th\u1EBF",
    "log.title": "Ghi nh\u1EADn ho\u1EA1t \u0111\u1ED9ng",
    "log.addTask": "Th\xEAm c\xF4ng vi\u1EC7c",
    "log.sub": "m\u1ED9t ghi ch\xFA hay c\xF4ng vi\u1EC7c, th\u1EB3ng l\xEAn timeline n\xE0y",
    "log.kind": "Lo\u1EA1i",
    "log.kindNote": "Ghi ch\xFA",
    "log.kindTask": "C\xF4ng vi\u1EC7c",
    "log.subject": "Ti\xEAu \u0111\u1EC1",
    "log.body": "N\u1ED9i dung",
    "log.dueAt": "Ng\xE0y \u0111\u1EBFn h\u1EA1n",
    "log.save": "Ghi nh\u1EADn",
    "log.saving": "\u0110ang ghi nh\u1EADn\u2026",
    "compose.reply": "Tr\u1EA3 l\u1EDDi",
    "compose.relink": "Li\xEAn k\u1EBFt l\u1EA1i",
    "compose.draftWithAi": "So\u1EA1n b\u1EB1ng AI",
    "compose.drafting": "\u0110ang so\u1EA1n\u2026",
    "compose.discardDraft": "B\u1ECF b\u1EA3n nh\xE1p",
    "compose.discardDraftHint": "Vi\u1EC7c n\xE0y b\xE1o cho Voice DNA c\u1EE7a b\u1EA1n bi\u1EBFt b\u1EA3n nh\xE1p ch\u01B0a \u0111\u1EA1t. V\u0103n b\u1EA3n do AI t\u1EA1o kh\xF4ng bao gi\u1EDD \u0111\u01B0\u1EE3c gi\u1EEF l\u1EA1i.",
    "compose.aiDisclosureTitle": "B\u1EA3n nh\xE1p c\xF3 AI h\u1ED7 tr\u1EE3",
    "compose.aiDisclosureFallback": "B\u1EA3n nh\xE1p n\xE0y do AI t\u1EA1o. H\xE3y \u0111\u1ECDc v\xE0 s\u1EEDa tr\u01B0\u1EDBc khi g\u1EEDi.",
    "compose.voiceVersion": "D\u1EF1ng t\u1EEB kho v\u0103n b\u1EA3n c\u1EE7a b\u1EA1n \xB7 v{n}",
    "compose.provisional": "Gi\u1ECDng v\u0103n t\u1EA1m th\u1EDDi",
    "compose.provisionalHint": "Voice DNA c\u1EE7a b\u1EA1n v\u1EABn \u0111ang \u0111\u01B0\u1EE3c d\u1EF1ng. Gi\u1ECDng \u0111\xF3 \u0111\xE3 \u0111\u1ECBnh h\xECnh b\u1EA3n nh\xE1p n\xE0y y nh\u01B0 m\u1ED9t b\u1EA3n \u0111\xE3 ho\xE0n thi\u1EC7n \u2014 kh\xF4ng gi\u1EEF l\u1EA1i g\xEC c\u1EA3.",
    "compose.intent": '\u0110\u1ECBnh h\u01B0\u1EDBng b\u1EA3n nh\xE1p (kh\xF4ng b\u1EAFt bu\u1ED9c), v\xED d\u1EE5 "th\u01B0 nh\u1EAFc l\u1ECBch s\u1EF1"',
    "compose.to": "\u0110\u1EBFn",
    "compose.cc": "Cc",
    "compose.subject": "Ti\xEAu \u0111\u1EC1",
    "compose.noGroundableRecipient": "T\xE0i kho\u1EA3n n\xE0y ch\u01B0a c\xF3 li\xEAn h\u1EC7 n\xE0o \u2014 h\xE3y t\u1EF1 vi\u1EBFt th\u01B0, ho\u1EB7c th\xEAm li\xEAn h\u1EC7 tr\u01B0\u1EDBc",
    "compose.draftTo": "So\u1EA1n g\u1EEDi",
    "compose.draftToUnset": "Ch\u1ECDn li\xEAn h\u1EC7",
    "compose.relatedTo": "Li\xEAn quan \u0111\u1EBFn",
    "compose.relatedToNone": "To\xE0n b\u1ED9 t\xE0i kho\u1EA3n",
    "compose.basedOn": "D\u1EF1a tr\xEAn: {inputs}",
    "compose.whyThisDraft": "V\xEC sao c\xF3 b\u1EA3n nh\xE1p n\xE0y?",
    "compose.body": "N\u1ED9i dung",
    "compose.purpose": "M\u1EE5c \u0111\xEDch ch\u1EA5p thu\u1EADn",
    "compose.purposeHint": "L\u01B0\u1EE3t g\u1EEDi ch\u1EC9 \u0111\u01B0\u1EE3c ph\xE9p n\u1EBFu m\u1ECDi ng\u01B0\u1EDDi nh\u1EADn \u0111\u1EC1u \u0111\xE3 ch\u1EA5p thu\u1EADn cho m\u1EE5c \u0111\xEDch n\xE0y.",
    "compose.send": "G\u1EEDi",
    "compose.sendConfirmTitle": "G\u1EEDi email n\xE0y?",
    "compose.sendBody": "B\u1EA1n \u0111ang g\u1EEDi email n\xE0y ngay b\xE2y gi\u1EDD. \u0110\xE2y l\xE0 h\xE0nh \u0111\u1ED9ng g\u1EEDi ra ngo\xE0i, kh\xF4ng \u0111\u1EA3o ng\u01B0\u1EE3c \u0111\u01B0\u1EE3c.",
    "compose.sendMessageConfirmTitle": "G\u1EEDi tin nh\u1EAFn n\xE0y?",
    "compose.sendMessageBody": "B\u1EA1n \u0111ang g\u1EEDi tin nh\u1EAFn n\xE0y ngay b\xE2y gi\u1EDD. \u0110\xE2y l\xE0 h\xE0nh \u0111\u1ED9ng g\u1EEDi ra ngo\xE0i, kh\xF4ng \u0111\u1EA3o ng\u01B0\u1EE3c \u0111\u01B0\u1EE3c.",
    "compose.consentBlockedTitle": "B\u1ECB ch\u1EB7n g\u1EEDi \u2014 ch\u01B0a c\xF3 ch\u1EA5p thu\u1EADn",
    "compose.consentBlocked": "M\u1ED9t ng\u01B0\u1EDDi nh\u1EADn ch\u01B0a ch\u1EA5p thu\u1EADn cho m\u1EE5c \u0111\xEDch n\xE0y, n\xEAn l\u01B0\u1EE3t g\u1EEDi b\u1ECB ch\u1EB7n (m\u1EB7c \u0111\u1ECBnh t\u1EEB ch\u1ED1i).",
    "compose.consentGoto": "Xem l\u1EA1i ch\u1EA5p thu\u1EADn",
    "compose.draftUnavailable": "Kh\xF4ng d\xF9ng \u0111\u01B0\u1EE3c ph\u1EA7n so\u1EA1n nh\xE1p b\u1EB1ng AI (ch\u01B0a c\u1EA5u h\xECnh m\xF4 h\xECnh). B\u1EA1n v\u1EABn t\u1EF1 vi\u1EBFt email \u0111\u01B0\u1EE3c.",
    "compose.sendUnavailable": "Kh\xF4ng g\u1EEDi \u0111\u01B0\u1EE3c (ch\u01B0a c\u1EA5u h\xECnh b\u1ED9 g\u1EEDi th\u01B0).",
    "compose.mailboxNotSendCapable": "H\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n \u0111\xE3 k\u1EBFt n\u1ED1i \u0111\u1EC3 thu th\u1EADp nh\u01B0ng ch\u01B0a bao gi\u1EDD \u0111\u01B0\u1EE3c c\u1EA5p quy\u1EC1n g\u1EEDi. H\xE3y k\u1EBFt n\u1ED1i l\u1EA1i v\xE0 duy\u1EC7t quy\u1EC1n g\u1EEDi \u2014 h\u1ED9p th\u01B0 \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i t\u1EEB tr\u01B0\u1EDBc khi c\xF3 t\xEDnh n\u0103ng g\u1EEDi th\xEC kh\xF4ng n\xE2ng c\u1EA5p t\u1EA1i ch\u1ED7 \u0111\u01B0\u1EE3c.",
    "compose.mailboxNotSendCapableGoto": "K\u1EBFt n\u1ED1i l\u1EA1i h\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n",
    "compose.sharedUnsubscribeToken": "Th\u01B0 mang li\xEAn k\u1EBFt hu\u1EF7 \u0111\u0103ng k\xFD ch\u1EC9 \u0111\u1EBFn \u0111\u01B0\u1EE3c m\u1ED9t ng\u01B0\u1EDDi nh\u1EADn m\u1ED7i l\u1EA7n, v\xEC li\xEAn k\u1EBFt \u0111\xF3 ch\xEDnh l\xE0 h\u1ED3 s\u01A1 ch\u1EA5p thu\u1EADn c\u1EE7a ri\xEAng ng\u01B0\u1EDDi nh\u1EADn. H\xE3y g\u1EEDi ri\xEAng cho t\u1EEBng ng\u01B0\u1EDDi, kh\xF4ng d\xF9ng Cc.",
    "compose.multiRecipientWarning": "M\u1EE5c \u0111\xEDch n\xE0y mang li\xEAn k\u1EBFt hu\u1EF7 \u0111\u0103ng k\xFD, n\xEAn l\u01B0\u1EE3t g\u1EEDi cho nhi\u1EC1u h\u01A1n m\u1ED9t ng\u01B0\u1EDDi nh\u1EADn s\u1EBD b\u1ECB t\u1EEB ch\u1ED1i. H\xE3y g\u1EEDi ri\xEAng cho t\u1EEBng ng\u01B0\u1EDDi, kh\xF4ng d\xF9ng Cc.",
    "compose.relinkTitle": "Li\xEAn k\u1EBFt l\u1EA1i ho\u1EA1t \u0111\u1ED9ng n\xE0y",
    "compose.relinkTarget": "T\xECm m\u1ED9t ng\u01B0\u1EDDi, t\u1ED5 ch\u1EE9c, deal hay lead",
    "compose.relinkReplace": "Chuy\u1EC3n h\u1EB3n thay v\xEC li\xEAn k\u1EBFt th\xEAm",
    "compose.relinkReplaceHint": "Thay li\xEAn k\u1EBFt c\xF9ng lo\u1EA1i \u0111ang c\xF3 thay v\xEC th\xEAm m\u1ED9t li\xEAn k\u1EBFt n\u1EEFa.",
    "compose.relinkConfirm": "Li\xEAn k\u1EBFt l\u1EA1i",
    "compose.emptyRecipients": "H\xE3y th\xEAm \xEDt nh\u1EA5t m\u1ED9t ng\u01B0\u1EDDi nh\u1EADn.",
    "compose.removeRecipient": "G\u1EE1 {recipient}",
    "compose.actionFailed": "Y\xEAu c\u1EA7u th\u1EA5t b\u1EA1i. H\xE3y th\u1EED l\u1EA1i.",
    "tasks.overdue": "Qu\xE1 h\u1EA1n",
    "tasks.today": "H\xF4m nay",
    "tasks.upcoming": "S\u1EAFp t\u1EDBi",
    "tasks.undated": "Kh\xF4ng c\xF3 h\u1EA1n",
    "tasks.complete": "\u0110\xE1nh d\u1EA5u xong",
    "tasks.snooze": "Ho\xE3n 1 ng\xE0y",
    "tasks.detail": "C\xF4ng vi\u1EC7c",
    "tasks.isDone": "\u0110\xE3 ho\xE0n th\xE0nh",
    "tasks.logged": "\u0110\xE3 ghi nh\u1EADn",
    "tasks.new": "C\xF4ng vi\u1EC7c m\u1EDBi",
    "tasks.subject": "Ti\xEAu \u0111\u1EC1",
    "tasks.dueDate": "Ng\xE0y \u0111\u1EBFn h\u1EA1n",
    "tasks.remindAt": "Nh\u1EAFc t\xF4i l\xFAc",
    "tasks.remind": "Nh\u1EAFc t\xF4i",
    "tasks.reminder": "L\u1EDDi nh\u1EAFc",
    "tasks.setReminder": "\u0110\u1EB7t l\u1EDDi nh\u1EAFc",
    "tasks.clearReminder": "Xo\xE1 l\u1EDDi nh\u1EAFc",
    "reports.sub": "deal theo giai \u0111o\u1EA1n \u2014 ch\u01B0a tr\u1ECDng s\u1ED1 c\u1EA1nh c\xF3 tr\u1ECDng s\u1ED1",
    "reports.count": "Deal",
    "reports.unweighted": "Ch\u01B0a tr\u1ECDng s\u1ED1",
    "reports.weighted": "C\xF3 tr\u1ECDng s\u1ED1",
    "reports.planNote": "k\u1EBF ho\u1EA1ch \u0111\xE3 ch\u1EA1y v\xE0 nh\u1EEFng d\xF2ng m\xE0 con s\u1ED1 n\xE0y \u0111\u1ED1i chi\u1EBFu v\u1EC1",
    "reports.reportDeals": "Deal theo giai \u0111o\u1EA1n",
    "reports.reportForecast": "D\u1EF1 b\xE1o",
    "reports.reportOpenByCompany": "Deal \u0111ang m\u1EDF theo c\xF4ng ty",
    "reports.forecastBanner": "T\u1ED5ng theo nh\xF3m l\xE0 ch\u01B0a tr\u1ECDng s\u1ED1; con s\u1ED1 c\xF3 tr\u1ECDng s\u1ED1 tr\xEAn b\u1EA3ng l\xE0 \u03A3(gi\xE1 tr\u1ECB \xD7 x\xE1c su\u1EA5t giai \u0111o\u1EA1n) \u2014 hai con s\u1ED1 kh\xE1c nhau, v\xE0 \u0111\xF3 l\xE0 ch\u1EE7 \xFD.",
    "reports.company": "C\xF4ng ty",
    "reports.openDeals": "Deal \u0111ang m\u1EDF",
    "explain.sources": "C\xE1c d\xF2ng ngu\u1ED3n",
    "explain.definition": "Con s\u1ED1 n\xE0y \u0111\u01B0\u1EE3c suy ra th\u1EBF n\xE0o",
    "ai.sub": "mang Agent c\u1EE7a ri\xEAng b\u1EA1n \u2014 \u0111\u01B0\u1EE3c qu\u1EA3n tr\u1ECB b\u1EB1ng h\u1EE3p \u0111\u1ED3ng hai b\u1EADc",
    "ai.fromPalette": "T\u1EEB b\u1EA3ng l\u1EC7nh",
    "ai.tiers": "M\u1ED9t Agent \u0111\u01B0\u1EE3c ph\xE9p l\xE0m g\xEC",
    "ai.tierAutoExecute": "\u0110\u1ECDc v\xE0 so\u1EA1n nh\xE1p ch\u1EA1y ngay.",
    "ai.tierAutoExecuteDetail": "Tra c\u1EE9u, t\xF3m t\u1EAFt, b\u1EA3n nh\xE1p \u2014 th\u1EA5y \u0111\u01B0\u1EE3c, \u0111\u1EA3o ng\u01B0\u1EE3c \u0111\u01B0\u1EE3c, c\xF3 ghi nh\u1EADt k\xFD.",
    "ai.tierConfirmationRequired": "Ghi v\xE0 g\u1EEDi th\xEC ch\u1EDD b\u1EA1n.",
    "ai.tierConfirmationRequiredDetail": "L\u01B0\u1EE3t g\u1EEDi ra ngo\xE0i v\xE0 thay \u0111\u1ED5i b\u1EA3n ghi \u0111\u01B0\u1EE3c x\u1EBFp v\xE0o h\u1ED9p ph\xEA duy\u1EC7t tr\u01B0\u1EDBc.",
    "ai.connect": "K\u1EBFt n\u1ED1i m\u1ED9t Agent",
    "ai.connectDetail": "H\xE3y t\u1EA1o m\u1ED9t passport trong C\xE0i \u0111\u1EB7t r\u1ED3i tr\u1ECF b\u1EA5t k\u1EF3 Agent h\u1ED7 tr\u1EE3 MCP n\xE0o v\xE0o t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n. Agent ch\u1EC9 \u0111\u1ECDc \u0111\u01B0\u1EE3c nh\u1EEFng g\xEC b\u1EA1n th\u1EA5y \u0111\u01B0\u1EE3c.",
    "ai.paletteHint": "H\u1ECFi t\u1EEB b\u1EA5t c\u1EE9 \u0111\xE2u b\u1EB1ng",
    "settings.identity": "B\u1EA1n",
    "settings.preferences": "T\xF9y ch\u1ECDn",
    "settings.preferencesSub": "Giao di\u1EC7n v\xE0 ng\xF4n ng\u1EEF, cho tr\xECnh duy\u1EC7t n\xE0y.",
    "role.admin": "Qu\u1EA3n tr\u1ECB",
    "role.manager": "Qu\u1EA3n l\xFD",
    "role.rep": "Nh\xE2n vi\xEAn kinh doanh",
    "role.readOnly": "Ch\u1EC9 \u0111\u1ECDc",
    "role.ops": "V\u1EADn h\xE0nh",
    "inlineChoice.change": "\u0110\u1ED5i {field}",
    "inlineText.save": "L\u01B0u",
    "inlineText.cancel": "H\u1EE7y",
    "rbac.masked": "Gi\xE1 tr\u1ECB \u0111\xE3 che",
    "settings.saved": "\u0110\xE3 l\u01B0u.",
    "settings.passports": "Passport cho Agent",
    "settings.passportsSub": "Agent h\xE0nh \u0111\u1ED9ng v\u1EDBi danh ngh\u0129a c\u1EE7a b\u1EA1n, kh\xF4ng bao gi\u1EDD v\u01B0\u1EE3t qu\xE1 b\u1EA1n \u2014 m\u1ED7i l\u1EA7n g\u1ECDi \u0111\u1EC1u ki\u1EC3m tra l\u1EA1i ph\xE2n quy\u1EC1n c\u1EE7a b\u1EA1n",
    "passport.select": "Passport",
    "passport.noneOption": "Kh\xF4ng d\xF9ng passport",
    "settings.passportsLendHint": "\u0110\xE2y l\xE0 nh\u1EEFng passport c\u1EE7a b\u1EA1n \u0111\u1EC3 cho m\u01B0\u1EE3n. K\u1EBFt n\u1ED1i m\u1ED9t client MCP, n\xF3 s\u1EBD h\u1ECFi b\u1EA1n trao passport n\xE0o \u2014 k\u1EBFt n\u1ED1i \u0111\xF3 sau \u0111\xF3 mang \u0111\xFAng c\xE1c ph\u1EA1m vi c\u1EE7a passport \u1EA5y.",
    "settings.passportLabel": "T\xEAn Agent",
    "settings.mint": "T\u1EA1o passport",
    "agents.connected": "Agent \u0111\xE3 k\u1EBFt n\u1ED1i",
    "agents.connectedSub": "C\xE1c client MCP gi\u1EEF th\xF4ng tin x\xE1c th\u1EF1c c\u1EE7a ri\xEAng m\xECnh, sinh ra t\u1EEB m\u1ED9t passport b\u1EA1n cho m\u01B0\u1EE3n",
    "agents.noneConnected": "Ch\u01B0a c\xF3 Agent n\xE0o k\u1EBFt n\u1ED1i.",
    "agents.connectedOn": "k\u1EBFt n\u1ED1i {date}",
    "agents.lentFrom": "cho m\u01B0\u1EE3n t\u1EEB \u201C{label}\u201D",
    "agents.disconnect": "Ng\u1EAFt k\u1EBFt n\u1ED1i",
    "agents.disconnectNamed": "Ng\u1EAFt k\u1EBFt n\u1ED1i {client}",
    "agents.disconnected": "\u0111\xE3 ng\u1EAFt k\u1EBFt n\u1ED1i",
    "agents.lapsed": "th\xF4ng tin x\xE1c th\u1EF1c \u0111\xE3 h\u1EBFt h\u1EA1n",
    "agents.renewing": "\u0111ang gia h\u1EA1n",
    "agents.renewsBy": "th\xF4ng tin x\xE1c th\u1EF1c gia h\u1EA1n tr\u01B0\u1EDBc {date}",
    "agents.expiredOn": "th\xF4ng tin x\xE1c th\u1EF1c h\u1EBFt h\u1EA1n {date}",
    "agents.revokeGrant": "K\u1EBFt th\xFAc k\u1EBFt n\u1ED1i",
    "agents.revokeGrantNamed": "K\u1EBFt th\xFAc k\u1EBFt n\u1ED1i t\u1EDBi {client}",
    "agents.disconnectConfirm": "Vi\u1EC7c n\xE0y k\u1EBFt th\xFAc to\xE0n b\u1ED9 k\u1EBFt n\u1ED1i, kh\xF4ng ch\u1EC9 m\u1ED9t th\xF4ng tin x\xE1c th\u1EF1c: Agent m\u1EA5t quy\u1EC1n truy c\u1EADp \u1EDF l\u1EA7n g\u1ECDi k\u1EBF ti\u1EBFp v\xE0 kh\xF4ng gia h\u1EA1n \u0111\u01B0\u1EE3c. Mu\u1ED1n k\u1EBFt n\u1ED1i l\u1EA1i th\xEC ph\u1EA3i cho m\u01B0\u1EE3n passport l\u1EA7n n\u1EEFa.",
    "agents.connectHow": "K\u1EBFt n\u1ED1i m\u1ED9t Agent",
    "agents.connectSteps": "H\xE3y t\u1EA1o m\u1ED9t passport \u1EDF tr\xEAn, r\u1ED3i ch\u1EA1y m\u1ED9t trong c\xE1c l\u1EC7nh sau. Client s\u1EBD t\u1EF1 \u0111\u0103ng k\xFD v\xE0 \u0111\u01B0a b\u1EA1n quay l\u1EA1i \u0111\xE2y \u0111\u1EC3 ch\u1ECDn passport cho m\u01B0\u1EE3n.",
    "agents.connectAntigravityPath": "Antigravity kh\xF4ng c\xF3 l\u1EC7nh add \u2014 h\xE3y \u0111\u1EB7t kh\u1ED1i \u0111\xF3 v\xE0o ~/.gemini/config/mcp_config.json.",
    "agents.connectorOff": "Connector MCP \u0111ang t\u1EAFt tr\xEAn b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y.",
    "agents.connectorOffDetail": "Kh\xF4ng Agent n\xE0o k\u1EBFt n\u1ED1i \u0111\u01B0\u1EE3c cho \u0111\u1EBFn khi ng\u01B0\u1EDDi v\u1EADn h\xE0nh b\u1EADt l\xEAn. C\xE1c passport c\u1EE7a b\u1EA1n v\u1EABn d\xF9ng \u0111\u01B0\u1EE3c nh\u01B0 th\xF4ng tin x\xE1c th\u1EF1c REST.",
    "settings.tokenOnce": "Sao ch\xE9p ngay \u2014 token n\xE0y ch\u1EC9 hi\u1EC3n th\u1ECB m\u1ED9t l\u1EA7n.",
    "settings.token": "token",
    "settings.autonomy": "B\u1EADc t\u1EF1 ch\u1EE7",
    "settings.autonomySub": "c\xE1i g\xEC ch\u1EA1y ngay, c\xE1i g\xEC ch\u1EDD trong h\u1ED9p ph\xEA duy\u1EC7t",
    "settings.tierRead": "\u0110\u1ECDc, t\xF3m t\u1EAFt, so\u1EA1n nh\xE1p \u2014 ch\u1EA1y ngay, ghi nh\u1EADt k\xFD \u0111\u1EA7y \u0111\u1EE7.",
    "settings.tierSend": "G\u1EEDi email, \u0111\u1EB7t l\u1ECBch h\u1ECDp, thay \u0111\u1ED5i b\u1EA3n ghi \u2014 ch\u1EDD b\u1EA1n ph\xEA duy\u1EC7t.",
    "settings.tierAdvance": "Chuy\u1EC3n giai \u0111o\u1EA1n c\u1EE7a deal \u2014 lu\xF4n x\xE1c nh\u1EADn tr\u01B0\u1EDBc.",
    "settings.locked": "\u0111\xE3 kho\xE1",
    "settings.purposes": "M\u1EE5c \u0111\xEDch ch\u1EA5p thu\u1EADn",
    "settings.created": "t\u1EA1o {date}",
    "settings.expires": "h\u1EBFt h\u1EA1n {date}",
    "settings.revoked": "\u0111\xE3 thu h\u1ED3i",
    "settings.revoke": "Thu h\u1ED3i",
    "settings.revokeConfirm": "Th\xF4ng tin x\xE1c th\u1EF1c c\u1EE7a passport n\xE0y m\u1EA5t hi\u1EC7u l\u1EF1c ngay \u2014 Agent s\u1EBD m\u1EA5t quy\u1EC1n truy c\u1EADp \u1EDF l\u1EA7n g\u1ECDi k\u1EBF ti\u1EBFp.",
    "settings.automations": "T\u1EF1 \u0111\u1ED9ng ho\xE1",
    "settings.automationsSub": "danh m\u1EE5c kh\u1EDFi \u0111\u1EA7u c\xF3 gi\u1EDBi h\u1EA1n \u2014 b\u1EADt, \u0111\u1EB7t tham s\u1ED1, t\u1EA1m d\u1EEBng",
    "settings.openAutomations": "M\u1EDF tr\xECnh s\u1EEDa t\u1EF1 \u0111\u1ED9ng ho\xE1",
    "settings.dangerZone": "V\xF9ng nguy hi\u1EC3m",
    "settings.dangerZoneSub": "ch\u1EC9 d\xF9ng ngo\xE0i m\xF4i tr\u01B0\u1EDDng v\u1EADn h\xE0nh \u2014 kh\xF4ng th\u1EC3 ho\xE0n t\xE1c tr\xEAn b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y",
    "settings.resetDataDesc": "\u0110\u01B0a b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y v\u1EC1 tr\u1EA1ng th\xE1i kh\u1EDFi \u0111\u1ED9ng l\u1EA7n \u0111\u1EA7u. D\u1EEF li\u1EC7u nghi\u1EC7p v\u1EE5 v\xE0 c\u1EA5u h\xECnh c\u1EE7a t\u1ED5 ch\u1EE9c b\u1ECB xo\xE1 s\u1EA1ch; t\u1ED5 ch\u1EE9c c\xF9ng ng\u01B0\u1EDDi d\xF9ng c\u1EE7a n\xF3 \u0111\u01B0\u1EE3c gi\u1EEF l\u1EA1i v\xE0 v\u1EABn \u0111ang \u0111\u0103ng nh\u1EADp.",
    "settings.resetDataButton": "Xo\xE1 s\u1EA1ch d\u1EEF li\u1EC7u\u2026",
    "settings.resetDataConfirmTitle": "Xo\xE1 s\u1EA1ch to\xE0n b\u1ED9 d\u1EEF li\u1EC7u?",
    "settings.resetDataConfirmBody": "Nh\u1EADp t\xEAn t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n \u0111\u1EC3 x\xE1c nh\u1EADn. Kh\xF4ng th\u1EC3 ho\xE0n t\xE1c.",
    "settings.resetDataConfirmName": "Nh\u1EADp \u0111\xFAng t\xEAn t\u1ED5 ch\u1EE9c n\xE0y:",
    "settings.resetDataConfirmLabel": "X\xE1c nh\u1EADn t\xEAn t\u1ED5 ch\u1EE9c",
    "settings.resetDataResult": "\u0110\xE3 xo\xE1 {tables} b\u1EA3ng, {jobs} d\xF2ng t\xE1c v\u1EE5, {streams} lu\u1ED3ng s\u1EF1 ki\u1EC7n, {keys} kho\xE1 b\u1ED9 nh\u1EDB \u0111\u1EC7m v\xE0 {objects} t\u1EC7p \u0111\xE3 l\u01B0u.",
    "settings.resetDataDrainWarning": "Khi b\u1EAFt \u0111\u1EA7u xo\xE1 s\u1EA1ch, v\u1EABn c\xF2n m\u1ED9t t\xE1c v\u1EE5 n\u1EC1n \u0111ang ch\u1EA1y. T\xE1c v\u1EE5 \u0111\xF3 s\u1EBD th\u1EA5t b\u1EA1i v\xEC d\u1EEF li\u1EC7u \u0111\xE3 b\u1ECB xo\xE1 \u2014 v\xF4 h\u1EA1i, nh\u01B0ng s\u1EBD c\xF3 m\u1ED9t l\u1ED7i trong nh\u1EADt k\xFD.",
    "settings.audit": "Nh\u1EADt k\xFD ki\u1EC3m to\xE1n",
    "audit.you": "B\u1EA1n",
    "audit.teammate": "M\u1ED9t \u0111\u1ED3ng nghi\u1EC7p",
    "audit.system": "H\u1EC7 th\u1ED1ng",
    "audit.onBehalfOfYou": "thay m\u1EB7t b\u1EA1n",
    "audit.onBehalfOfTeammate": "thay m\u1EB7t m\u1ED9t \u0111\u1ED3ng nghi\u1EC7p",
    "settings.auditSub": "m\u1ECDi h\xE0nh \u0111\u1ED9ng \u0111\u1EC1u \u0111\u01B0\u1EE3c quy tr\xE1ch \u2014 ng\u01B0\u1EDDi, Agent hay connector",
    "settings.auditFilters": "B\u1ED9 l\u1ECDc",
    "settings.auditEntries": "B\u1EA3n ghi",
    "settings.auditActor": "T\xE1c nh\xE2n",
    "settings.auditEntity": "Lo\u1EA1i th\u1EF1c th\u1EC3",
    "settings.auditEntityId": "ID th\u1EF1c th\u1EC3",
    "settings.auditAction": "H\xE0nh \u0111\u1ED9ng",
    "settings.auditFrom": "T\u1EEB",
    "settings.auditTo": "\u0110\u1EBFn",
    "settings.auditExpand": "Xem chi ti\u1EBFt thay \u0111\u1ED5i",
    "settings.auditRule": "Quy t\u1EAFc ph\xE2n quy\u1EC1n",
    "settings.auditOnBehalf": "thay m\u1EB7t",
    "settings.privacy": "H\u1ED9p y\xEAu c\u1EA7u quy\u1EC1n ri\xEAng t\u01B0",
    "settings.privacySub": "y\xEAu c\u1EA7u c\u1EE7a ch\u1EE7 th\u1EC3 d\u1EEF li\u1EC7u k\xE8m th\u1EDDi h\u1EA1n lu\u1EADt \u0111\u1ECBnh",
    "settings.due": "h\u1EA1n {date}",
    "privacy.addPurpose": "Th\xEAm m\u1EE5c \u0111\xEDch",
    "privacy.purposeKey": "Kho\xE1",
    "privacy.purposeLabel": "Nh\xE3n",
    "privacy.purposeDoi": "C\u1EA7n x\xE1c nh\u1EADn k\xE9p",
    "privacy.purposeCreate": "T\u1EA1o m\u1EE5c \u0111\xEDch",
    "privacy.purposeAppendOnly": "M\u1ED9t m\u1EE5c \u0111\xEDch \u0111\xE3 t\u1EA1o th\xEC kh\xF4ng \u0111\u1ED5i t\xEAn hay xo\xE1 \u0111\u01B0\u1EE3c \u2014 danh m\u1EE5c ch\u1EC9 th\xEAm m\u1EDBi. H\xE3y ch\u1ECDn kho\xE1 th\u1EADt c\u1EA9n th\u1EADn.",
    "privacy.facetAll": "T\u1EA5t c\u1EA3",
    "privacy.overdue": "Qu\xE1 h\u1EA1n",
    "privacy.closed": "\u0110\xE3 \u0111\xF3ng \u2014 m\u1ED9t y\xEAu c\u1EA7u \u0111\xE3 \u0111\xF3ng kh\xF4ng bao gi\u1EDD m\u1EDF l\u1EA1i. M\u1ED1i lo m\u1EDBi l\xE0 m\u1ED9t y\xEAu c\u1EA7u m\u1EDBi.",
    "privacy.assignee": "Ng\u01B0\u1EDDi x\u1EED l\xFD",
    "privacy.assigneeUnassignable": "\u0110\xE3 \u0111\u1EB7t ng\u01B0\u1EDDi x\u1EED l\xFD th\xEC kh\xF4ng xo\xE1 \u0111\u01B0\u1EE3c \u1EDF \u0111\xE2y.",
    "privacy.resolution": "K\u1EBFt lu\u1EADn",
    "privacy.resolutionRequired": "\u0110\xF3ng m\u1ED9t y\xEAu c\u1EA7u th\xEC ph\u1EA3i c\xF3 c\xE2u tr\u1EA3 l\u1EDDi c\u1EE7a n\xF3.",
    "privacy.movedOn": "Y\xEAu c\u1EA7u n\xE0y \u0111\xE3 \u0111i ti\u1EBFp \u2014 ng\u01B0\u1EDDi kh\xE1c quy\u1EBFt \u0111\u1ECBnh tr\u01B0\u1EDBc r\u1ED3i. H\xE3y \u0111\u1ECDc l\u1EA1i b\xEAn d\u01B0\u1EDBi.",
    "privacy.inProgress": "\u0110ang x\u1EED l\xFD",
    "privacy.fulfil": "Th\u1EF1c hi\u1EC7n",
    "privacy.reject": "T\u1EEB ch\u1ED1i",
    "privacy.newRequest": "Y\xEAu c\u1EA7u m\u1EDBi",
    "privacy.kind": "Lo\u1EA1i",
    "privacy.person": "Ng\u01B0\u1EDDi",
    "privacy.subjectRef": "Tham chi\u1EBFu ch\u1EE7 th\u1EC3",
    "privacy.dueAt": "H\u1EA1n",
    "privacy.openRequest": "M\u1EDF y\xEAu c\u1EA7u",
    "privacy.erasureNeedsPerson": "M\u1ED9t y\xEAu c\u1EA7u xo\xE1 d\u1EEF li\u1EC7u ph\u1EA3i n\xEAu \u0111\xEDch danh m\u1ED9t ng\u01B0\u1EDDi trong t\u1ED5 ch\u1EE9c n\xE0y \u2014 th\u1EF1c hi\u1EC7n n\xF3 s\u1EBD xo\xE1 b\u1EA3n ghi \u0111\xF3. Ch\u1EE7 th\u1EC3 d\u1EA1ng v\u0103n b\u1EA3n t\u1EF1 do th\xEC kh\xF4ng xo\xE1 \u0111\u01B0\u1EE3c.",
    "privacy.accessManual": "Y\xEAu c\u1EA7u truy c\u1EADp d\u1EEF li\u1EC7u \u0111\u01B0\u1EE3c th\u1EF1c hi\u1EC7n th\u1EE7 c\xF4ng: h\xE3y ghi l\u1EA1i nh\u1EEFng g\xEC b\u1EA1n \u0111\xE3 g\u1EEDi v\xE0o ph\u1EA7n k\u1EBFt lu\u1EADn. H\u1EC7 th\u1ED1ng n\xE0y kh\xF4ng t\u1EF1 t\u1EADp h\u1EE3p hay xu\u1EA5t d\u1EEF li\u1EC7u thay b\u1EA1n.",
    "privacy.fulfilErasureTitle": "Th\u1EF1c hi\u1EC7n y\xEAu c\u1EA7u xo\xE1 d\u1EEF li\u1EC7u",
    "privacy.erasureIrreversible": "Thao t\xE1c n\xE0y xo\xE1 v\u0129nh vi\u1EC5n ng\u01B0\u1EDDi \u0111\xF3 tr\xEAn to\xE0n h\u1EC7 th\u1ED1ng \u2014 b\u1EA3n ghi, ho\u1EA1t \u0111\u1ED9ng \u0111\xE3 thu th\u1EADp v\xE0 c\xE1c gi\xE1 tr\u1ECB d\u1EABn xu\u1EA5t. Kh\xF4ng th\u1EC3 ho\xE0n t\xE1c. Ch\xEDnh l\u1EA7n xo\xE1 n\xE0y c\u0169ng \u0111\u01B0\u1EE3c ghi v\xE0o nh\u1EADt k\xFD ki\u1EC3m to\xE1n.",
    "privacy.typeErase": "Nh\u1EADp ERASE \u0111\u1EC3 x\xE1c nh\u1EADn",
    "privacy.erasureConfirm": "Xo\xE1 + ch\u1EB7n",
    "privacy.legalHold": "B\u1ECB ch\u1EB7n \u2014 l\u1EC7nh l\u01B0u gi\u1EEF ph\xE1p l\xFD. Ng\u01B0\u1EDDi n\xE0y \u0111ang trong th\u1EDDi h\u1EA1n l\u01B0u gi\u1EEF theo lu\u1EADt, n\xEAn quy\u1EC1n xo\xE1 kh\xF4ng th\u1EAFng \u1EDF \u0111\xE2y (Art. 17(3)(b)). Vi\u1EC7c ch\u1EB7n \xE1p d\u1EE5ng cho m\u1ECDi vai tr\xF2, k\u1EC3 c\u1EA3 qu\u1EA3n tr\u1ECB \u2014 kh\xF4ng c\xF3 ngo\u1EA1i l\u1EC7. L\u1EA7n th\u1EED n\xE0y \u0111\xE3 \u0111\u01B0\u1EE3c ghi v\xE0o nh\u1EADt k\xFD ki\u1EC3m to\xE1n.",
    "settings.pipelines": "Pipeline",
    "settings.pipelinesSub": "C\u1EA5u h\xECnh pipeline v\xE0 c\xE1c giai \u0111o\u1EA1n c\u1EE7a ch\xFAng.",
    "pipeline.new": "Pipeline m\u1EDBi",
    "pipeline.edit": "S\u1EEDa pipeline",
    "pipeline.name": "T\xEAn",
    "pipeline.default": "M\u1EB7c \u0111\u1ECBnh",
    "pipeline.notDefault": "Kh\xF4ng m\u1EB7c \u0111\u1ECBnh",
    "pipeline.position": "V\u1ECB tr\xED",
    "stage.new": "Giai \u0111o\u1EA1n m\u1EDBi",
    "stage.edit": "S\u1EEDa giai \u0111o\u1EA1n",
    "stage.name": "T\xEAn",
    "stage.semantic": "Ng\u1EEF ngh\u0129a",
    "stage.winProb": "X\xE1c su\u1EA5t th\u1EAFng",
    "stage.semOpen": "\u0110ang m\u1EDF",
    "stage.semWon": "Th\u1EAFng",
    "stage.semLost": "Thua",
    "ob.read": "\u0110\u1ECDc",
    "ob.confirm": "X\xE1c nh\u1EADn",
    "ob.url": "Website",
    "ob.urlScheme": "https://",
    "ob.back": "Quay l\u1EA1i",
    "ob.finish": "V\xE0o t\u1ED5 ch\u1EE9c",
    "ob.restoring": "\u0110ang kh\xF4i ph\u1EE5c thi\u1EBFt l\u1EADp c\u1EE7a b\u1EA1n\u2026",
    "ob.readKick": "B\u01B0\u1EDBc 1 / 4 \xB7 th\xF4ng tin c\xF4ng ty",
    "ob.readTitle": "C\xF4ng ty c\u1EE7a b\u1EA1n",
    "ob.readSub": "\u0110\u1ECDc t\u1EEB website c\u1EE7a b\u1EA1n, ho\u1EB7c t\u1EF1 nh\u1EADp.",
    "ob.readChoice": "Ch\u1ECDn c\xE1ch m\xF4 t\u1EA3 c\xF4ng ty c\u1EE7a b\u1EA1n",
    "ob.readWebsite": "\u0110\u1ECDc website c\u1EE7a t\xF4i",
    "ob.readWebsiteSub": "T\xF4i s\u1EBD t\xECm hi\u1EC3u; b\u1EA1n duy\u1EC7t t\u1EEBng chi ti\u1EBFt.",
    "ob.readManual": "B\u1EA1n t\u1EF1 k\u1EC3 cho t\xF4i",
    "ob.readManualSub": "T\xF4i h\u1ECFi t\u1EEBng c\xE2u m\u1ED9t.",
    "ob.readTrustTitle": "T\xF4i ch\u1EC9 \u0111\u1ECDc c\xE1c trang c\xF4ng khai. ",
    "ob.readTrustBody": "T\xF4i kh\xF4ng l\u01B0u g\xEC cho \u0111\u1EBFn khi b\u1EA1n x\xE1c nh\u1EADn.",
    "ob.coreIntroTitle": "Tr\u01B0\u1EDBc ti\xEAn, t\xF4i c\u1EA7n bi\u1EBFt ph\xE1p nh\xE2n c\u1EE7a b\u1EA1n.",
    "ob.coreIntroBody": "T\xF4i c\u1EA7n t\xEAn ph\xE1p l\xFD, \u0111\u1ECBa ch\u1EC9 v\xE0 m\xE3 s\u1ED1 thu\u1EBF. Sau \u0111\xF3 t\xF4i t\xECm hi\u1EC3u b\u1EA1n b\xE1n g\xEC cho ai.",
    "ob.coreLegalKicker": "T\xF4i b\u1EAFt \u0111\u1EA7u t\u1EEB danh t\xEDnh ph\xE1p l\xFD",
    "ob.corePathLabel": "Nh\u1EEFng g\xEC t\xF4i s\u1EBD t\xECm hi\u1EC3u",
    "ob.corePathLegal": "Danh t\xEDnh ph\xE1p l\xFD",
    "ob.corePathOffer": "S\u1EA3n ph\u1EA9m d\u1ECBch v\u1EE5",
    "ob.corePathCustomer": "Kh\xE1ch h\xE0ng",
    "ob.coreReadingPage": "T\xF4i \u0111ang \u0111\u1ECDc",
    "ob.coreWebsiteTitle": "T\xF4i n\xEAn \u0111\u1ECDc website n\xE0o?",
    "ob.coreWebsiteBody": "T\xF4i \u0111\u1ECDc ph\u1EA7n th\xF4ng tin ph\xE1p l\xFD tr\u01B0\u1EDBc, r\u1ED3i \u0111\u1EBFn s\u1EA3n ph\u1EA9m, kh\xE1ch h\xE0ng v\xE0 \u0111\u1ECBnh v\u1ECB.",
    "ob.corePreparing": "T\xF4i \u0111ang chu\u1EA9n b\u1ECB \u0111\u1ECDc {host}",
    "ob.coreLegalReading": "T\xF4i \u0111ang \u0111\u1ECDc danh t\xEDnh ph\xE1p l\xFD tr\xEAn {host}",
    "ob.coreLegalReadingBody": "T\xF4i t\xECm th\xF4ng tin ph\xE1p l\xFD, \u0111\u1ECBa ch\u1EC9 v\xE0 m\xE3 s\u1ED1 thu\u1EBF. G\xEC kh\xF4ng n\xEAu th\xEC \u0111\u1EC3 tr\u1ED1ng.",
    "ob.coreBusinessReading": "T\xF4i \u0111ang t\xECm hi\u1EC3u c\xE1ch c\xF4ng ty v\u1EADn h\xE0nh",
    "ob.coreBusinessReadingBody": "T\xF4i \u0111ang n\u1ED1i s\u1EA3n ph\u1EA9m, kh\xE1ch h\xE0ng v\xE0 \u0111\u1ECBnh v\u1ECB v\u1EDBi \u0111\xFAng \u0111o\u1EA1n v\u0103n b\u1EA3n c\xF4ng khai ch\u1EE9ng minh cho ch\xFAng.",
    "ob.coreReady": "T\xF4i t\xECm \u0111\u01B0\u1EE3c {count} chi ti\u1EBFt c\xF4ng ty c\xF3 d\u1EABn ngu\u1ED3n",
    "ob.corePartial": "T\xF4i t\xECm \u0111\u01B0\u1EE3c {count} chi ti\u1EBFt h\u1EEFu \xEDch, c\xF2n v\xE0i ch\u1ED7 tr\u1ED1ng",
    "ob.coreReadyBody": "T\xF4i ch\u01B0a l\u01B0u g\xEC. H\xE3y r\xE0 so\xE1t danh t\xEDnh ph\xE1p l\xFD tr\u01B0\u1EDBc, r\u1ED3i \u0111\u1EBFn s\u1EA3n ph\u1EA9m d\u1ECBch v\u1EE5.",
    "ob.coreDeferredBody": "T\xF4i s\u1EBD t\u1EF1 \u0111\u1ED9ng \u0111\u1ECDc ti\u1EBFp.",
    "ob.coreFailedBody": "T\xF4i kh\xF4ng \u0111\u1ECDc ch\u1EAFc \u0111\u01B0\u1EE3c website n\xE0y n\xEAn d\u1EEBng thay v\xEC \u0111o\xE1n. B\u1EA1n t\u1EF1 cho t\xF4i bi\u1EBFt nh\xE9.",
    "ob.coreFindingsTitle": "Nh\u1EEFng g\xEC t\xF4i t\xECm \u0111\u01B0\u1EE3c v\xE0 ch\u1EE9ng minh \u0111\u01B0\u1EE3c",
    "ob.coreFindingsBody": "M\u1ED7i gi\xE1 tr\u1ECB \u0111\u1EC1u k\xE8m \u0111o\u1EA1n v\u0103n b\u1EA3n c\xF4ng khai. G\xEC kh\xF4ng x\xE1c minh \u0111\u01B0\u1EE3c th\xEC \u0111\u1EC3 tr\u1ED1ng.",
    "ob.ai.identity": "Ch\xE0o b\u1EA1n, t\xF4i l\xE0 Margince",
    "ob.ai.role": "AI t\xECm hi\u1EC3u c\xF4ng ty c\u1EE7a b\u1EA1n",
    "ob.ai.speaker": "M",
    "ob.ai.speakerName": "Margince",
    "ob.ai.ready": "T\xF4i \u0111\xE3 s\u1EB5n s\xE0ng t\xECm hi\u1EC3u",
    "ob.ai.configured": "AI \u0111\xE3 c\u1EA5u h\xECnh",
    "ob.ai.modelsUsed": "M\xF4 h\xECnh d\xF9ng cho t\xE1c v\u1EE5 n\xE0y",
    "ob.ai.route": "T\xE1c v\u1EE5 \xB7 b\u1EADc \xB7 nh\xE0 cung c\u1EA5p",
    "ob.ai.calls": "L\u01B0\u1EE3t g\u1ECDi AI",
    "ob.ai.tokens": "Token",
    "ob.ai.latency": "\u0110\u1ED9 tr\u1EC5 m\xF4 h\xECnh",
    "ob.ai.estimatedCost": "Chi ph\xED \u01B0\u1EDBc t\xEDnh c\u1EE7a nh\xE0 cung c\u1EA5p",
    "ob.ai.partialEstimate": "Ch\u01B0a \u0111\u1EA7y \u0111\u1EE7 \xB7 c\xF3 ph\u1EA7n d\xF9ng ch\u01B0a c\xF3 gi\xE1",
    "ob.ai.awaitingModel": "Hi\u1EC7n sau l\u01B0\u1EE3t g\u1ECDi m\xF4 h\xECnh \u0111\u1EA7u ti\xEAn",
    "ob.ai.notAvailableYet": "Ch\u01B0a c\xF3",
    "ob.ai.runtimeUnavailable": "Kh\xF4ng xem \u0111\u01B0\u1EE3c chi ti\u1EBFt v\u1EADn h\xE0nh",
    // The runtime disclosure is a chip you can open rather than a permanent
    // band: cost is stated WHILE it is being spent, but a reader deciding
    // whether a legal entity is right should not have to read a billing table
    // to get to it.
    "ob.ai.runtimeChip": "C\xE1i g\xEC \u0111ang tr\u1EA3 l\u1EDDi, v\xE0 t\u1ED1n bao nhi\xEAu",
    "ob.ai.answeringNow": "C\xE1i g\xEC \u0111ang tr\u1EA3 l\u1EDDi ngay l\xFAc n\xE0y",
    "ob.ai.runScope": "Ch\u1EC9 ri\xEAng l\u1EA7n ch\u1EA1y n\xE0y. Nh\u1EADt k\xFD \u0111\u1EA7y \u0111\u1EE7 n\u1EB1m \u1EDF C\xE0i \u0111\u1EB7t \u2192 AI.",
    "ob.ai.tier.localSmall": "c\u1EE5c b\u1ED9, nhanh",
    "ob.ai.tier.cheapCloud": "\u0111\xE1m m\xE2y, ti\u1EBFt ki\u1EC7m",
    "ob.ai.tier.premium": "suy lu\u1EADn cao c\u1EA5p",
    "ob.ai.tier.frontier": "suy lu\u1EADn ti\xEAn phong",
    "ob.ai.tier.localLarge": "c\u1EE5c b\u1ED9, m\u1EA1nh",
    // The rail footer's plain-language line: the exact ids sit one click away
    // in the runtime chip's "Configured AI" row, so this says only what a
    // non-technical reader needs at a glance — how many models, and where.
    "ob.ai.summary.cloud.one": "1 m\xF4 h\xECnh, ch\u1EA1y tr\xEAn \u0111\xE1m m\xE2y",
    "ob.ai.summary.cloud.other": "{count} m\xF4 h\xECnh, ch\u1EA1y tr\xEAn \u0111\xE1m m\xE2y",
    "ob.ai.summary.local.one": "1 m\xF4 h\xECnh, ch\u1EA1y c\u1EE5c b\u1ED9",
    "ob.ai.summary.local.other": "{count} m\xF4 h\xECnh, ch\u1EA1y c\u1EE5c b\u1ED9",
    "ob.ai.summary.hybrid.one": "1 m\xF4 h\xECnh, chia gi\u1EEFa \u0111\xE1m m\xE2y v\xE0 c\u1EE5c b\u1ED9",
    "ob.ai.summary.hybrid.other": "{count} m\xF4 h\xECnh, chia gi\u1EEFa \u0111\xE1m m\xE2y v\xE0 c\u1EE5c b\u1ED9",
    "ob.ai.summary.development.one": "1 m\xF4 h\xECnh, ch\u1EBF \u0111\u1ED9 ph\xE1t tri\u1EC3n",
    "ob.ai.summary.development.other": "{count} m\xF4 h\xECnh, ch\u1EBF \u0111\u1ED9 ph\xE1t tri\u1EC3n",
    "ob.ai.summary.none": "Ch\u01B0a c\u1EA5u h\xECnh m\xF4 h\xECnh n\xE0o",
    "ob.ai.summaryProviders.one": "1 nh\xE0 cung c\u1EA5p \u0111\xE3 c\u1EA5u h\xECnh",
    "ob.ai.summaryProviders.other": "{count} nh\xE0 cung c\u1EA5p \u0111\xE3 c\u1EA5u h\xECnh",
    "ob.ai.readFirst": "H\xE3y b\u1EAFt \u0111\u1EA7u thi\u1EBFt l\u1EADp c\xF4ng ty tr\u01B0\u1EDBc khi h\u1ECFi v\u1EC1 ph\u1EA7n n\xE0y.",
    "ob.ai.liveArtifact": "B\u1EA3n d\u1EF1ng tr\u1EF1c ti\u1EBFp, r\xE0 so\xE1t \u0111\u01B0\u1EE3c",
    "ob.ai.companyKnowledge": "Nh\u1EEFng g\xEC t\xF4i hi\u1EC3u v\u1EC1 c\xF4ng ty c\u1EE7a b\u1EA1n",
    "ob.ai.companyKnowledgeBody": "B\u1EB1ng ch\u1EE9ng t\u1EEB website \u0111\u01B0\u1EE3c gi\u1EEF t\xE1ch kh\u1ECFi cu\u1ED9c tr\xF2 chuy\u1EC7n. B\u1EA1n quy\u1EBFt \u0111\u1ECBnh \u0111i\u1EC1u g\xEC tr\u1EDF th\xE0nh th\xF4ng tin c\xF4ng ty.",
    "ob.ai.companyKnowledgeManualBody": "C\xE2u tr\u1EA3 l\u1EDDi c\u1EE7a b\u1EA1n v\xE0 g\u1EE3i \xFD c\u1EE7a t\xF4i v\u1EABn s\u1EEDa \u0111\u01B0\u1EE3c \u1EDF \u0111\xE2y. B\u1EA1n quy\u1EBFt \u0111\u1ECBnh \u0111i\u1EC1u g\xEC tr\u1EDF th\xE0nh th\xF4ng tin c\xF4ng ty.",
    "ob.ai.askPlaceholder": "H\u1ECFi t\xF4i v\u1EC1 m\u1ED9t ph\xE1t hi\u1EC7n, s\u1EEDa m\u1ED9t chi ti\u1EBFt, ho\u1EB7c cho bi\u1EBFt t\xF4i \u0111\xE3 b\u1ECF s\xF3t g\xEC\u2026",
    "ob.ai.send": "G\u1EEDi cho Margince",
    "ob.ai.reviewBoundary": "\u1EDE \u0111\xE2y t\xF4i ch\u1EC9 \u0111\u1EC1 xu\u1EA5t thay \u0111\u1ED5i. T\xF4i ch\u1EC9 \xE1p d\u1EE5ng v\xE0o b\u1EA3n nh\xE1p c\u1EE7a b\u1EA1n khi b\u1EA1n duy\u1EC7t.",
    "ob.ai.confirmBoundary": "Kh\xF4ng g\xEC tr\u1EDF th\xE0nh th\xF4ng tin c\xF4ng ty cho \u0111\u1EBFn khi b\u1EA1n x\xE1c nh\u1EADn b\u1EA3n nh\xE1p n\xE0y.",
    "ob.ai.confirmCompany": "X\xE1c nh\u1EADn v\xE0 l\u01B0u c\xF4ng ty",
    "ob.ai.thinking": "T\xF4i \u0111ang xem l\u1EA1i t\u1EADp h\u1ED3 s\u01A1 v\xE0 chu\u1EA9n b\u1ECB c\xE2u tr\u1EA3 l\u1EDDi\u2026",
    "ob.ai.suggestedChanges": "Thay \u0111\u1ED5i \u0111\u01B0\u1EE3c \u0111\u1EC1 xu\u1EA5t cho b\u1EA3n nh\xE1p c\u1EE7a b\u1EA1n",
    "ob.ai.applyChanges": "\xC1p d\u1EE5ng v\xE0o b\u1EA3n nh\xE1p",
    "ob.ai.applied": "\u0110\xE3 \xE1p d\u1EE5ng v\xE0o b\u1EA3n nh\xE1p",
    "ob.ai.finding": "ph\xE1t hi\u1EC7n c\xF3 d\u1EABn ngu\u1ED3n",
    "ob.ai.findings": "ph\xE1t hi\u1EC7n c\xF3 d\u1EABn ngu\u1ED3n",
    "ob.continueManual": "K\u1EC3 cho t\xF4i thay v\xEC \u0111\u1ECDc",
    "ob.reviewFindings": "R\xE0 so\xE1t nh\u1EEFng g\xEC t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.live": "Tr\u1EF1c ti\u1EBFp",
    "ob.readingHost": "T\xF4i \u0111ang t\xECm hi\u1EC3u {host}",
    "ob.readStatus.queued": "T\xF4i \u0111ang chu\u1EA9n b\u1ECB",
    "ob.readStatus.deferred": "T\xF4i \u0111ang ch\u1EDD h\u1EA1n m\u1EE9c AI",
    "ob.readStatus.reading": "T\xF4i \u0111ang \u0111\u1ECDc",
    "ob.readStatus.ready": "T\xF4i \u0111\xE3 \u0111\u1ECDc xong",
    "ob.readStatus.partial": "T\xF4i \u0111\xE3 xong, c\xF2n v\xE0i ch\u1ED7 tr\u1ED1ng",
    "ob.readStatus.failed": "T\xF4i c\u1EA7n b\u1EA1n gi\xFAp",
    "ob.readStatus.confirmed": "T\xF4i \u0111\xE3 l\u01B0u l\u1EF1a ch\u1ECDn c\u1EE7a b\u1EA1n",
    "ob.readStatus.abandoned": "T\xF4i \u0111\xE3 d\u1EEBng",
    "ob.phaseDiscover": "T\xF4i \u0111ang t\xECm c\xE1c trang",
    "ob.phaseExtract": "T\xF4i \u0111ang r\xFAt ra d\u1EEF ki\u1EC7n c\xF3 d\u1EABn ngu\u1ED3n",
    "ob.phaseReady": "T\xF4i \u0111ang chu\u1EA9n b\u1ECB ph\u1EA7n r\xE0 so\xE1t",
    "ob.pagesRead": "trang t\xF4i \u0111\xE3 \u0111\u1ECDc",
    "ob.legalEntitiesFound": "ph\xE1p nh\xE2n t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.profileFindings": "chi ti\u1EBFt h\u1ED3 s\u01A1 t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.usefulFacts": "d\u1EEF ki\u1EC7n kh\xE1c t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.coverageDetails": "Nh\u1EEFng g\xEC t\xF4i \u0111\xE3 \u0111\u1ECDc v\xE0 kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "ob.legalFoundTitle": "Ph\xE1p nh\xE2n t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.legalFoundBody": "M\u1ED7i kh\u1ED1i gi\u1EEF t\xEAn \u0111\u0103ng k\xFD, \u0111\u1ECBa ch\u1EC9 v\xE0 m\xE3 s\u1ED1 thu\u1EBF. B\u1EA1n ch\u1ECDn ph\xE1p nh\xE2n c\u1EE7a m\xECnh khi r\xE0 so\xE1t.",
    "ob.legalEntity": "Ph\xE1p nh\xE2n",
    "ob.confirmWebsite": "T\xF4i d\u1EABn ngu\u1ED3n ph\u1EA7n n\xE0y t\u1EEB {count} trang c\xF4ng khai. B\u1EA1n s\u1EEDa \u0111\u01B0\u1EE3c m\u1ECDi th\u1EE9; gi\xE1 tr\u1ECB n\xE0o kh\xF4ng \u0111\u1EE5ng t\u1EDBi th\xEC v\u1EABn gi\u1EEF b\u1EB1ng ch\u1EE9ng.",
    "ob.confirmManual": "B\u1EA1n n\xF3i tr\u1EF1c ti\u1EBFp v\u1EDBi t\xF4i, n\xEAn t\xF4i s\u1EBD l\u01B0u c\xE2u tr\u1EA3 l\u1EDDi c\u1EE7a b\u1EA1n d\u01B0\u1EDBi d\u1EA1ng kh\u1EB3ng \u0111\u1ECBnh c\u1EE7a con ng\u01B0\u1EDDi.",
    "ob.legalTitle": "T\xF4i n\xEAn d\xF9ng ph\xE1p nh\xE2n n\xE0o?",
    "ob.legalSub": "T\xF4i t\xECm th\u1EA5y v\xE0i ph\xE1p nh\xE2n trong ph\u1EA7n th\xF4ng tin ph\xE1p l\xFD. H\xE3y ch\u1ECDn ph\xE1p nh\xE2n c\u1EE7a b\u1EA1n v\xE0 t\xF4i s\u1EBD \u0111i\u1EC1n chi ti\u1EBFt.",
    "ob.factsTitle": "D\u1EEF ki\u1EC7n kh\xE1c t\xF4i t\xECm \u0111\u01B0\u1EE3c",
    "ob.factsSelected": "\u0110\xE3 ch\u1ECDn {selected} / {total}",
    "ob.factsSub": "H\xE3y b\u1ECF ch\u1ECDn nh\u1EEFng g\xEC kh\xF4ng n\xEAn tr\u1EDF th\xE0nh th\xF4ng tin c\xF4ng ty \u2014 ch\u1ECDn \u0111\u01B0\u1EE3c t\u1ED1i \u0111a 100 d\u1EEF ki\u1EC7n.",
    "ob.nowUnderstands": "Gi\u1EDD t\xF4i \u0111\xE3 hi\u1EC3u",
    "ob.contextReady": "T\xF4i d\xF9ng \u0111\u01B0\u1EE3c ng\u1EEF c\u1EA3nh n\xE0y cho b\u1EA3n nh\xE1p, t\xECm ki\u1EBFm, Agent v\xE0 Voice DNA, lu\xF4n k\xE8m ngu\u1ED3n.",
    "ob.s1.kick": "B\u01B0\u1EDBc 2 / 5 \xB7 x\xE1c nh\u1EADn",
    "ob.s1.title": "R\xE0 so\xE1t nh\u1EEFng g\xEC t\xF4i t\xECm hi\u1EC3u \u0111\u01B0\u1EE3c v\u1EC1 c\xF4ng ty b\u1EA1n",
    "ob.s1.sub": "T\xF4i ch\u1EC9 \u0111i\u1EC1n nh\u1EEFng g\xEC ch\u1EE9ng minh \u0111\u01B0\u1EE3c t\u1EEB website c\u1EE7a b\u1EA1n. H\xE3y s\u1EEDa l\u1EA1i ch\u1ED7 n\xE0o sai.",
    "ob.s1.urlPlaceholder": "congtycuaban.com",
    "ob.s1.identityLabel": "Ph\xE1p nh\xE2n",
    "ob.s1.offerLabel": "S\u1EA3n ph\u1EA9m v\xE0 d\u1ECBch v\u1EE5",
    "ob.s1.customerLabel": "Kh\xE1ch h\xE0ng",
    "ob.s1.salesLabel": "\u0110\u1ECBnh v\u1ECB v\xE0 b\u1ED1i c\u1EA3nh b\xE1n h\xE0ng",
    "ob.s1.fieldRequired": "B\u1EAFt bu\u1ED9c.",
    "ob.s1.requiredMissing": "H\xE3y \u0111i\u1EC1n nh\u1EEFng m\u1EE5c n\xE0y tr\u01B0\u1EDBc khi ti\u1EBFp t\u1EE5c: {fields}",
    "ob.s1.saving": "\u0110ang l\u01B0u\u2026",
    "ob.s1.saveFailed": "Kh\xF4ng l\u01B0u \u0111\u01B0\u1EE3c c\xF4ng ty c\u1EE7a b\u1EA1n",
    "ob.s1.savedNote": "\u0110\xE3 l\u01B0u v\xE0o t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n. S\u1EEDa g\xEC \u1EDF \u0111\xE2y r\u1ED3i ti\u1EBFp t\u1EE5c l\xE0 l\u01B0u l\u1EA1i l\u1EA7n n\u1EEFa.",
    "ob.s1.omitLabel": "T\xF4i kh\xF4ng b\u1ECBa g\xEC c\u1EA3",
    "ob.s1.omitBody": "T\xF4i ch\u1EC9 \u0111i\u1EC1n nh\u1EEFng g\xEC tr\xEDch d\u1EABn \u0111\u01B0\u1EE3c t\u1EEB website c\u1EE7a b\u1EA1n. Ch\u1ED7 n\xE0o t\xF4i kh\xF4ng x\xE1c minh \u0111\u01B0\u1EE3c th\xEC b\u1EA1n t\u1EF1 b\u1ED5 sung.",
    "ob.readGo": "\u0110\u1ECDc website c\u1EE7a t\xF4i",
    "ob.trustPublic": "T\xF4i ch\u1EC9 \u0111\u1ECDc website c\xF4ng khai c\u1EE7a b\u1EA1n. Kh\xF4ng c\u1EA7n \u0111\u0103ng nh\u1EADp.",
    "ob.urlWillRead": "T\xF4i s\u1EBD \u0111\u1ECDc {host}",
    "ob.readFromSite": "\u0111\u1ECDc t\u1EEB website",
    "ob.failTitle": "T\xF4i \u0111\u1ECDc \u0111\u01B0\u1EE3c qu\xE1 \xEDt t\u1EEB website n\xE0y",
    "ob.tryAnother": "Th\u1EED \u0111\u1ECBa ch\u1EC9 kh\xE1c",
    "ob.manualChapterLegal": "Ph\xE1p nh\xE2n c\u1EE7a b\u1EA1n",
    "ob.manualChapterOffer": "S\u1EA3n ph\u1EA9m v\xE0 d\u1ECBch v\u1EE5",
    "ob.manualChapterCustomer": "Kh\xE1ch h\xE0ng l\xFD t\u01B0\u1EDFng",
    "ob.manualChapterSales": "C\xE1ch b\u1EA1n b\xE1n h\xE0ng",
    "ob.manualNext": "C\xE2u h\u1ECFi ti\u1EBFp theo",
    "ob.manualLater": "B\u1ED5 sung sau",
    "ob.manualReview": "R\xE0 so\xE1t c\xE2u tr\u1EA3 l\u1EDDi c\u1EE7a t\xF4i",
    "ob.manualRequired": "B\u1EAFt bu\u1ED9c \u0111\u1EC3 c\xF3 h\u1ED3 s\u01A1 c\xF4ng ty d\xF9ng \u0111\u01B0\u1EE3c",
    "ob.manualOptional": "Kh\xF4ng b\u1EAFt bu\u1ED9c \u2014 \u0111\u1EC3 tr\u1ED1ng th\xEC b\u1ED5 sung sau",
    "ob.manual.display_name": "Kh\xE1ch h\xE0ng bi\u1EBFt c\xF4ng ty b\u1EA1n qua t\xEAn n\xE0o?",
    "ob.manual.display_nameHint": "H\xE3y d\xF9ng t\xEAn c\xF4ng ty ho\u1EB7c t\xEAn giao d\u1ECBch quen thu\u1ED9c; t\xEAn n\xE0y hi\u1EC7n kh\u1EAFp Margince.",
    "ob.manual.legal_name": "T\xEAn ph\xE1p l\xFD \u0111\xE3 \u0111\u0103ng k\xFD \u0111\u1EA7y \u0111\u1EE7 l\xE0 g\xEC?",
    "ob.manual.legal_nameHint": "K\xE8m c\u1EA3 lo\u1EA1i h\xECnh ph\xE1p l\xFD, v\xED d\u1EE5 C\xF4ng ty TNHH, C\xF4ng ty c\u1ED5 ph\u1EA7n, GmbH hay Ltd. Kh\xF4ng \xE1p d\u1EE5ng th\xEC b\u1ED5 sung sau.",
    "ob.manual.registered_address": "\u0110\u1ECBa ch\u1EC9 \u0111\u0103ng k\xFD l\xE0 g\xEC?",
    "ob.manual.registered_addressHint": "H\xE3y d\xF9ng \u0111\u1ECBa ch\u1EC9 ch\xEDnh th\u1EE9c tr\xEAn gi\u1EA5y \u0111\u0103ng k\xFD kinh doanh ho\u1EB7c trang th\xF4ng tin ph\xE1p l\xFD.",
    "ob.manual.register_vat": "S\u1ED1 \u0111\u0103ng k\xFD v\xE0 m\xE3 s\u1ED1 thu\u1EBF/UID l\xE0 g\xEC?",
    "ob.manual.register_vatHint": "Nh\u1EADp \u0111\xFAng nh\u01B0 tr\xEAn gi\u1EA5y t\u1EDD \u0111\u01B0\u1EE3c c\u1EA5p. Kh\xF4ng c\xF3 th\xEC \u0111\u1EC3 tr\u1ED1ng.",
    "ob.manual.industry": "C\xF4ng ty thu\u1ED9c ng\xE0nh n\xE0o?",
    "ob.manual.industryHint": "H\xE3y ch\u1ECDn c\xE1ch m\xF4 t\u1EA3 m\xE0 kh\xE1ch h\xE0ng nh\u1EADn ra ngay.",
    "ob.manual.history": "C\xF3 ph\u1EA7n l\u1ECBch s\u1EED c\xF4ng ty n\xE0o \u0111\xE1ng \u0111\u1EC3 Margince bi\u1EBFt kh\xF4ng?",
    "ob.manual.historyHint": "V\xED d\u1EE5 n\u0103m th\xE0nh l\u1EADp, g\u1ED1c g\xE1c ho\u1EB7c m\u1ED9t thay \u0111\u1ED5i quan tr\u1ECDng trong c\xF4ng ty.",
    "ob.manual.offer_summary": "B\u1EA1n b\xE1n s\u1EA3n ph\u1EA9m hay d\u1ECBch v\u1EE5 g\xEC?",
    "ob.manual.offer_summaryHint": "M\u1ED9t hai c\xE2u c\u1EE5 th\u1EC3 l\xE0 \u0111\u1EE7. \u0110\xE2y l\xE0 ph\u1EA7n m\xF4 t\u1EA3 kinh doanh Margince s\u1EBD d\xF9ng.",
    "ob.manual.value_proposition": "S\u1EA3n ph\u1EA9m d\u1ECBch v\u1EE5 n\xE0y mang l\u1EA1i k\u1EBFt qu\u1EA3 g\xEC?",
    "ob.manual.value_propositionHint": "H\xE3y n\xF3i v\u1EC1 gi\xE1 tr\u1ECB kh\xE1ch h\xE0ng nh\u1EADn \u0111\u01B0\u1EE3c, kh\xF4ng ch\u1EC9 t\xEDnh n\u0103ng s\u1EA3n ph\u1EA9m.",
    "ob.manual.usp": "\u0110i\u1EC1u g\xEC khi\u1EBFn kh\xE1ch h\xE0ng ch\u1ECDn b\u1EA1n?",
    "ob.manual.uspHint": "H\xE3y n\xEAu kh\xE1c bi\u1EC7t r\xF5 nh\u1EA5t v\xE0 c\xF3 \xFD ngh\u0129a nh\u1EA5t so v\u1EDBi c\xE1c l\u1EF1a ch\u1ECDn kh\xE1c.",
    "ob.manual.icp": "Kh\xE1ch h\xE0ng l\xFD t\u01B0\u1EDFng c\u1EE7a b\u1EA1n l\xE0 ai?",
    "ob.manual.icpHint": "H\xE3y m\xF4 t\u1EA3 c\xF4ng ty hay ng\u01B0\u1EDDi h\u01B0\u1EDFng l\u1EE3i nhi\u1EC1u nh\u1EA5t \u2014 quy m\xF4, ng\xE0nh, ho\xE0n c\u1EA3nh hay khu v\u1EF1c.",
    "ob.manual.buying_center": "Ai \u0111\xE1nh gi\xE1, mua ho\u1EB7c duy\u1EC7t vi\u1EC7c mua?",
    "ob.manual.buying_centerHint": "H\xE3y li\u1EC7t k\xEA c\xE1c vai tr\xF2 th\u01B0\u1EDDng g\u1EB7p v\xE0 ai l\xE0 ng\u01B0\u1EDDi quy\u1EBFt \u0111\u1ECBnh cu\u1ED1i c\xF9ng.",
    "ob.manual.customer_pains": "V\u1EA5n \u0111\u1EC1 n\xE0o \u0111\u01B0a nh\u1EEFng kh\xE1ch h\xE0ng \u0111\xF3 \u0111\u1EBFn v\u1EDBi b\u1EA1n?",
    "ob.manual.customer_painsHint": "H\xE3y d\xF9ng \u0111\xFAng c\xE1ch kh\xE1ch h\xE0ng t\u1EF1 m\xF4 t\u1EA3 v\u1EA5n \u0111\u1EC1 c\u1EE7a h\u1ECD.",
    "ob.manual.desired_outcomes": "H\u1ECD \u0111ang mu\u1ED1n \u0111\u1EA1t \u0111\u01B0\u1EE3c \u0111i\u1EC1u g\xEC?",
    "ob.manual.desired_outcomesHint": "H\xE3y m\xF4 t\u1EA3 k\u1EBFt qu\u1EA3 th\u1EF1c t\u1EBF ho\u1EB7c k\u1EBFt qu\u1EA3 kinh doanh m\xE0 h\u1ECD quan t\xE2m.",
    "ob.manual.buying_intents": "Th\u01B0\u1EDDng th\xEC d\u1EA5u hi\u1EC7u n\xE0o cho th\u1EA5y \xFD \u0111\u1ECBnh mua?",
    "ob.manual.buying_intentsHint": "V\xED d\u1EE5 m\u1ED9t d\u1EF1 \xE1n m\u1EDBi, m\u1ED9t \u0111\u1EE3t tuy\u1EC3n d\u1EE5ng, m\u1ED9t c\xE1i h\u1EA1n ho\u1EB7c m\u1ED9t tr\u1EE5c tr\u1EB7c v\u1EADn h\xE0nh.",
    "ob.manual.common_objections": "B\u1EA1n hay nghe nh\u1EEFng ph\u1EA3n \u0111\u1ED1i n\xE0o nh\u1EA5t?",
    "ob.manual.common_objectionsHint": "H\xE3y n\xEAu c\u1EA3 nh\u1EEFng b\u0103n kho\u0103n th\u01B0\u1EDDng l\xE0m ch\u1EADm ho\u1EB7c ch\u1EB7n m\u1ED9t l\u01B0\u1EE3t mua.",
    "ob.manual.sales_motion": "M\u1ED9t th\u01B0\u01A1ng v\u1EE5 \u0111i\u1EC3n h\xECnh di\u1EC5n ra th\u1EBF n\xE0o?",
    "ob.manual.sales_motionHint": "H\xE3y m\xF4 t\u1EA3 ch\u1EB7ng \u0111\u01B0\u1EDDng t\u1EEB l\u1EA7n trao \u0111\u1ED5i \u0111\u1EA7u ti\xEAn \u0111\u1EBFn l\xFAc quy\u1EBFt \u0111\u1ECBnh, k\u1EC3 c\u1EA3 d\xF9ng th\u1EED hay \u0111\u1EA5u th\u1EA7u n\u1EBFu c\xF3.",
    "ob.field.display_name": "T\xEAn c\xF4ng ty",
    "ob.field.offer_summary": "B\u1EA1n b\xE1n g\xEC?",
    "ob.field.icp": "Kh\xE1ch h\xE0ng l\xFD t\u01B0\u1EDFng",
    "ob.field.buying_center": "Ai quy\u1EBFt \u0111\u1ECBnh mua",
    "ob.field.value_proposition": "Gi\xE1 tr\u1ECB mang l\u1EA1i",
    "ob.field.usp": "\u0110i\u1EC1u l\xE0m b\u1EA1n kh\xE1c bi\u1EC7t",
    "ob.field.customer_pains": "V\u1EA5n \u0111\u1EC1 c\u1EE7a kh\xE1ch h\xE0ng",
    "ob.field.desired_outcomes": "K\u1EBFt qu\u1EA3 mong mu\u1ED1n",
    "ob.field.buying_intents": "D\u1EA5u hi\u1EC7u \xFD \u0111\u1ECBnh mua",
    "ob.field.common_objections": "Ph\u1EA3n \u0111\u1ED1i th\u01B0\u1EDDng g\u1EB7p",
    "ob.field.sales_motion": "C\xE1ch b\xE1n h\xE0ng",
    "ob.field.legal_name": "T\xEAn ph\xE1p l\xFD \u0111\xE3 \u0111\u0103ng k\xFD",
    "ob.field.registered_address": "\u0110\u1ECBa ch\u1EC9 \u0111\u0103ng k\xFD",
    "ob.field.register_vat": "S\u1ED1 \u0111\u0103ng k\xFD / m\xE3 s\u1ED1 thu\u1EBF",
    "ob.field.industry": "Ng\xE0nh",
    "ob.field.history": "L\u1ECBch s\u1EED c\xF4ng ty",
    "ob.s3.title": "H\xE3y xem b\u1EA1n \u0111\xE3 d\u1EF1ng \u0111\u01B0\u1EE3c g\xEC \u2014",
    "ob.s3.titleEm": "m\xE0 ch\u01B0a k\u1EBFt n\u1ED1i g\xEC c\u1EA3.",
    "ob.s3.sub": "T\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n \u0111\xE3 bi\u1EBFt c\xF4ng vi\u1EC7c v\xE0 gi\u1ECDng v\u0103n. K\u1EBFt n\u1ED1i h\u1ED9p th\u01B0, n\xF3 s\u1EBD t\u1EF1 \u0111\u1EA7y l\xEAn.",
    "ob.s3.subNoVoice": "T\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n \u0111\xE3 bi\u1EBFt c\xF4ng vi\u1EC7c kinh doanh. K\u1EBFt n\u1ED1i h\u1ED9p th\u01B0, n\xF3 s\u1EBD t\u1EF1 \u0111\u1EA7y l\xEAn.",
    "ob.s3.cardProfile": "H\u1ED3 s\u01A1 kinh doanh",
    "ob.s3.cardProfileBody": "\u0110\xE3 x\xE1c nh\u1EADn v\xE0 l\u01B0u v\xE0o trang c\xF4ng ty. Tr\u01B0\u1EDDng \u0111\u1ECDc t\u1EEB website v\u1EABn gi\u1EEF ngu\u1ED3n.",
    "ob.s3.cardProfileSkippedBody": "\u0110\xE3 \u0111\u1ECDc t\u1EEB website nh\u01B0ng ch\u01B0a l\u01B0u: b\u1EA1n b\u1ECF qua b\u01B0\u1EDBc x\xE1c nh\u1EADn. Quay l\u1EA1i x\xE1c nh\u1EADn nh\xE9.",
    "ob.s3.cardVoice": "Gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    "ob.s3.cardVoiceBody": "D\u1EF1ng t\u1EEB kho v\u0103n b\u1EA3n b\u1EA1n v\u1EEBa \u0111\u01B0a. Ngay t\u1EEB \u0111\u1EA7u, b\u1EA3n nh\xE1p \u0111\xE3 nghe ra gi\u1ECDng b\u1EA1n.",
    "ob.s3.cardVoiceSkippedBody": "B\u1EA1n \u0111\xE3 b\u1ECF qua b\u01B0\u1EDBc n\xE0y, n\xEAn b\u1EA3n nh\xE1p d\xF9ng gi\u1ECDng trung t\xEDnh. D\u1EF1ng gi\u1ECDng trong C\xE0i \u0111\u1EB7t.",
    "ob.s3.cardPipeline": "Pipeline b\xE1n h\xE0ng",
    "ob.s3.cardPipelineBody": "M\u1EABu B2B chu\u1EA9n 7 giai \u0111o\u1EA1n, ch\u1EC9nh theo ng\xE0nh c\u1EE7a b\u1EA1n. Tr\u1ED1ng cho \u0111\u1EBFn khi b\u1EA1n k\u1EBFt n\u1ED1i.",
    "ob.s3.cardDraft": "M\u1ED9t b\u1EA3n nh\xE1p m\u1EABu, vi\u1EBFt b\u1EB1ng gi\u1ECDng c\u1EE7a b\u1EA1n",
    "ob.s3.cardDraftExample": "M\u1ED9t b\u1EA3n nh\xE1p m\u1EABu",
    "ob.s3.cardDraftBody": "Xem ngay b\xEAn d\u01B0\u1EDBi.",
    "ob.s3.exampleTag": "V\xED d\u1EE5 minh ho\u1EA1 \u2014 ch\u01B0a vi\u1EBFt t\u1EEB d\u1EEF li\u1EC7u c\u1EE7a b\u1EA1n",
    "ob.s3.exampleProspect": "Nordwind Robotics",
    "ob.s3.draftSample": "Ti\xEAu \u0111\u1EC1: M\u1ED9t c\xE2u h\u1ECFi nhanh v\u1EC1 d\xE2y chuy\u1EC1n l\u1EAFp r\xE1p c\u1EE7a b\u1EA1n\n\nCh\xE0o {{name}} \u2014 t\xF4i th\u1EA5y {company} \u0111ang l\u1EAFp r\xE1p r\u1EDDi \u1EDF quy m\xF4 l\u1EDBn. B\xEAn t\xF4i gi\xFAp nh\u1EEFng \u0111\u1ED9i nh\u01B0 b\xEAn b\u1EA1n \u0111\u01B0a m\u1ED9t cell robot v\xE0o ch\u1EA1y trong 6 tu\u1EA7n m\xE0 kh\xF4ng ph\u1EA3i b\u1ECF h\u1EC7 PLC hi\u1EC7n c\xF3. D\xE0nh 15 ph\xFAt xem th\u1EED nh\xE9? Th\xE2n, Lars",
    "ob.s3.originLabel": "Pipeline n\xE0y t\u1EEB \u0111\xE2u ra",
    "ob.s3.originBody": "M\u1EABu giai \u0111o\u1EA1n B2B chu\u1EA9n, ch\u1EC9nh theo ng\xE0nh t\u1EEB l\u1EA7n \u0111\u1ECDc. Tr\u1ED1ng cho \u0111\u1EBFn khi b\u1EA1n k\u1EBFt n\u1ED1i. B\u1EA1n duy\u1EC7t c\xE1i n\xE0o th\xE0nh deal.",
    "ob.s3.stillNothing": "V\u1EABn ch\u01B0a k\u1EBFt n\u1ED1i g\xEC. B\u1EA1n quy\u1EBFt \u0111\u1ECBnh khi n\xE0o \u0111i\u1EC1u \u0111\xF3 thay \u0111\u1ED5i.",
    "ob.s4.sub": "B\u1EA1n \u0111\xE3 d\u1EF1ng xong b\u1ED9 n\xE3o. H\xE3y k\u1EBFt n\u1ED1i h\u1ED9p th\u01B0 v\xE0 CRM s\u1EBD t\u1EF1 \u0111\u1EA7y l\xEAn \u2014 ng\u01B0\u1EDDi, c\xF4ng ty v\xE0 deal \u0111\u01B0\u1EE3c thu th\u1EADp t\u1EF1 \u0111\u1ED9ng, b\u1EA1n kh\xF4ng ph\u1EA3i g\xF5 tay.",
    "ob.s4.provGoogle": "Google",
    "ob.s4.provMicrosoft": "Microsoft",
    "ob.s4.provImap": "H\u1ED9p th\u01B0 b\u1EA5t k\u1EF3 (IMAP)",
    "ob.s4.microsoftBtn": "Cho ph\xE9p truy c\u1EADp Microsoft c\u1EE7a t\xF4i",
    "ob.s4.microsoftHint": "Ch\u1EC9 \u0111\u1ECDc email. B\u1EA1n ng\u1EAFt k\u1EBFt n\u1ED1i l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c trong C\xE0i \u0111\u1EB7t.",
    "ob.s4.microsoftUnverified": "B\u1EA1n c\xF3 th\u1EC3 th\u1EA5y th\xF4ng b\xE1o \u201C\u1EE9ng d\u1EE5ng ch\u01B0a x\xE1c minh\u201D \u2014 \u0111\xF3 ch\xEDnh l\xE0 b\u1EA3n t\u1EF1 v\u1EADn h\xE0nh n\xE0y, kh\xF4ng ph\u1EA3i b\xEAn th\u1EE9 ba.",
    "ob.s4.microsoftFailed": "K\u1EBFt n\u1ED1i Microsoft ch\u01B0a ho\xE0n t\u1EA5t.",
    "ob.s4.connectOkTitle": "\u0110\xE3 k\u1EBFt n\u1ED1i",
    "ob.s4.connectOkBody": "H\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n \u0111\xE3 \u0111\u01B0\u1EE3c li\xEAn k\u1EBFt. Vi\u1EC7c thu th\u1EADp b\u1EAFt \u0111\u1EA7u t\u1EEB l\u1EA7n \u0111\u1ED3ng b\u1ED9 k\u1EBF ti\u1EBFp.",
    "ob.s4.connectVerifying": "\u0110ang x\xE1c nh\u1EADn k\u1EBFt n\u1ED1i\u2026",
    "ob.s4.connectLive": "\u0110ang ch\u1EA1y v\xE0 thu th\u1EADp",
    "ob.s4.connectConfirmFailed": "Kh\xF4ng x\xE1c nh\u1EADn \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i.",
    "ob.s4.connectRetry": "H\xE3y v\xE0o C\xE0i \u0111\u1EB7t \u2192 T\xEDch h\u1EE3p \u0111\u1EC3 th\u1EED k\u1EBFt n\u1ED1i l\u1EA1i.",
    "ob.s4.connectDenied": "B\u1EA1n \u0111\xE3 t\u1EEB ch\u1ED1i c\u1EA5p quy\u1EC1n \u2014 kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i.",
    "ob.s4.googleBtn": "Cho ph\xE9p truy c\u1EADp Gmail c\u1EE7a t\xF4i",
    "ob.s4.soon": "S\u1EAFp c\xF3",
    "ob.s4.googleHint": "\u0110\u1ECDc th\u01B0 c\u1EE7a b\u1EA1n v\xE0 ch\u1EC9 g\u1EEDi nh\u1EEFng g\xEC b\u1EA1n duy\u1EC7t. B\u1EA1n c\u1EA5p quy\u1EC1n tr\xEAn m\xE0n h\xECnh c\u1EE7a Google v\xE0 ng\u1EAFt k\u1EBFt n\u1ED1i l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c.",
    "ob.s4.googleUnverified": "N\u1EBFu Google b\xE1o \u201C\u1EE9ng d\u1EE5ng ch\u01B0a x\xE1c minh\u201D, ch\u1ECDn N\xE2ng cao \u2192 Ti\u1EBFp t\u1EE5c. Kh\xF4ng g\xEC \u0111\u01B0\u1EE3c g\u1EEDi n\u1EBFu b\u1EA1n ch\u01B0a duy\u1EC7t.",
    "ob.s4.googleOkTitle": "\u0110\xE3 k\u1EBFt n\u1ED1i Gmail",
    "ob.s4.googleOkBody": "Vi\u1EC7c thu th\u1EADp \u0111ang ch\u1EA1y n\u1EC1n \u2014 email m\u1EDBi l\xEAn timeline trong kho\u1EA3ng m\u1ED9t ph\xFAt, v\xE0 t\u1EEB gi\u1EDD t\u1EF1 gi\u1EEF \u0111\u1ED3ng b\u1ED9.",
    "ob.s4.googleLive": "\u0110\xE3 x\xE1c minh k\u1EBFt n\u1ED1i \u2014 thu th\u1EADp n\u1EC1n \u0111ang b\u1EADt",
    "dedupe.title": "C\xF3 th\u1EC3 tr\xF9ng l\u1EB7p",
    "dedupe.intro": "Nh\u1EEFng c\u1EB7p m\xE0 lu\u1ED3ng thu th\u1EADp \u0111\xE1nh d\u1EA5u l\xE0 nhi\u1EC1u kh\u1EA3 n\u0103ng c\xF9ng m\u1ED9t ng\u01B0\u1EDDi hay c\xF9ng m\u1ED9t c\xF4ng ty. Vi\u1EC7c g\u1ED9p gi\u1EEF l\u1EA1i l\u1ECBch s\u1EED c\u1EE7a c\u1EA3 hai b\u1EA3n ghi; vi\u1EC7c b\u1ECF qua b\xE1o cho h\u1EC7 th\u1ED1ng \u0111\u1EEBng h\u1ECFi v\u1EC1 c\u1EB7p n\xE0y n\u1EEFa.",
    "dedupe.loading": "\u0110ang t\u1EA3i h\xE0ng \u0111\u1EE3i r\xE0 so\xE1t\u2026",
    "dedupe.empty": "Kh\xF4ng c\xF3 tr\xF9ng l\u1EB7p n\xE0o \u0111ang ch\u1EDD \u2014 h\xE0ng \u0111\u1EE3i \u0111\xE3 s\u1EA1ch.",
    "dedupe.confidence": "\u0110\u1ED9 tin c\u1EADy khi kh\u1EDBp:",
    "dedupe.field": "Tr\u01B0\u1EDDng",
    "dedupe.left": "Gi\u1EEF b\xEAn tr\xE1i",
    "dedupe.right": "Gi\u1EEF b\xEAn ph\u1EA3i",
    "dedupe.kindPerson": "Ng\u01B0\u1EDDi",
    "dedupe.kindOrganization": "C\xF4ng ty",
    "dedupe.mergeCta": "G\u1ED9p v\xE0o b\u1EA3n \u0111\xE3 ch\u1ECDn",
    "dedupe.notDuplicateCta": "Kh\xF4ng ph\u1EA3i tr\xF9ng l\u1EB7p",
    "dedupe.decided": "\u0110\xE3 l\u01B0u quy\u1EBFt \u0111\u1ECBnh.",
    "dedupe.undoCta": "Ho\xE0n t\xE1c",
    "dedupe.undone": "\u0110\xE3 m\u1EDF l\u1EA1i c\u1EB7p n\xE0y.",
    "dedupe.dismissNote": "B\u1ECF qua",
    "backfill.title": "Nh\u1EADp l\u1ECBch s\u1EED th\u01B0 c\u1EE7a b\u1EA1n",
    "backfill.intro": "H\xE3y ch\u1ECDn nh\u1EADp ng\u01B0\u1EE3c l\u1EA1i bao xa. B\u1EA1n s\u1EBD th\u1EA5y ph\u1EA1m vi v\xE0 chi ph\xED \u01B0\u1EDBc t\xEDnh tr\u01B0\u1EDBc khi c\xF3 g\xEC ch\u1EA1y \u2014 v\xE0 b\u1ECF qua h\u1EB3n b\u01B0\u1EDBc n\xE0y c\u0169ng \u0111\u01B0\u1EE3c.",
    "backfill.windowLabel": "Kho\u1EA3ng th\u1EDDi gian nh\u1EADp",
    "backfill.window3m": "3 th\xE1ng",
    "backfill.window6m": "6 th\xE1ng",
    "backfill.window12m": "12 th\xE1ng",
    "backfill.previewCta": "Cho t\xF4i xem ph\u1EA1m vi tr\u01B0\u1EDBc",
    "backfill.previewLoading": "\u0110ang \u0111\u1EBFm h\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n\u2026",
    "backfill.estimateMessages": "S\u1ED1 th\u01B0 trong kho\u1EA3ng n\xE0y:",
    "backfill.estimateCost": "Chi ph\xED AI \u01B0\u1EDBc t\xEDnh:",
    "backfill.estimateNote": "\u0110\xE2y l\xE0 \u01B0\u1EDBc t\xEDnh, kh\xF4ng ph\u1EA3i ho\xE1 \u0111\u01A1n \u2014 m\u1EE9c d\xF9ng th\u1EADt \u0111\u01B0\u1EE3c \u0111o v\xE0 hi\u1EC7n ra ngay khi ph\xE1t sinh.",
    "backfill.startCta": "B\u1EAFt \u0111\u1EA7u nh\u1EADp",
    "backfill.starting": "\u0110ang b\u1EAFt \u0111\u1EA7u\u2026",
    "backfill.skip": "B\u1ECF qua vi\u1EC7c nh\u1EADp l\u1ECBch s\u1EED",
    "backfill.skippedNote": "Kh\xF4ng nh\u1EADp l\u1ECBch s\u1EED. Th\u01B0 m\u1EDBi v\u1EABn \u0111\u01B0\u1EE3c thu th\u1EADp t\u1EEB gi\u1EDD tr\u1EDF \u0111i \u2014 b\u1EA1n c\xF3 th\u1EC3 b\u1EAFt \u0111\u1EA7u nh\u1EADp sau trong C\xE0i \u0111\u1EB7t.",
    "backfill.loading": "\u0110ang ki\u1EC3m tra tr\u1EA1ng th\xE1i nh\u1EADp\u2026",
    "backfill.statusUnavailable": "Hi\u1EC7n ch\u01B0a \u0111\u1ECDc \u0111\u01B0\u1EE3c tr\u1EA1ng th\xE1i nh\u1EADp \u2014 b\u1EA3n th\xE2n vi\u1EC7c thu th\u1EADp v\u1EABn ch\u1EA1y.",
    "backfill.queuedTitle": "\u0110\xE3 x\u1EBFp h\xE0ng l\u01B0\u1EE3t nh\u1EADp",
    "backfill.runningTitle": "\u0110ang nh\u1EADp l\u1ECBch s\u1EED th\u01B0 c\u1EE7a b\u1EA1n",
    "backfill.doneTitle": "\u0110\xE3 nh\u1EADp xong l\u1ECBch s\u1EED",
    "backfill.errorTitle": "L\u01B0\u1EE3t nh\u1EADp g\u1EB7p tr\u1EE5c tr\u1EB7c",
    "backfill.cancelledTitle": "\u0110\xE3 hu\u1EF7 l\u01B0\u1EE3t nh\u1EADp",
    "backfill.progressLabel": "Ti\u1EBFn \u0111\u1ED9 nh\u1EADp",
    "backfill.countScanned": "S\u1ED1 th\u01B0 \u0111\xE3 qu\xE9t",
    "backfill.countCaptured": "\u0110\xE3 thu th\u1EADp",
    "backfill.statEmails": "Email \u0111\xE3 thu th\u1EADp",
    "backfill.statPeople": "Ng\u01B0\u1EDDi",
    // The count is domains this run raised a company question for, not
    // companies created — a domain becomes one only if its site says so.
    "backfill.statCompanies": "C\xF4ng ty c\u1EA7n ki\u1EC3m tra",
    "backfill.errorNote": "H\u1EC7 th\u1ED1ng s\u1EBD t\u1EF1 th\u1EED l\u1EA1i; m\u1ECDi th\u1EE9 \u0111\xE3 thu th\u1EADp v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF.",
    "backfill.cancel": "D\u1EEBng l\u01B0\u1EE3t nh\u1EADp",
    "backfill.cancelledNote": "\u0110\xE3 d\u1EEBng. M\u1ECDi th\u1EE9 \u0111\xE3 thu th\u1EADp v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF.",
    "backfill.unsupportedNote": "Lo\u1EA1i h\u1ED9p th\u01B0 n\xE0y kh\xF4ng nh\u1EADp l\u1ECBch s\u1EED \u0111\u01B0\u1EE3c \u2014 ch\u1EC9 th\u01B0 m\u1EDBi \u0111\u01B0\u1EE3c thu th\u1EADp t\u1EEB gi\u1EDD tr\u1EDF \u0111i.",
    "backfill.narrowingNote": "\u0110\xE3 c\xF3 m\u1ED9t kho\u1EA3ng r\u1ED9ng h\u01A1n ch\u1EA1y cho h\u1ED9p th\u01B0 n\xE0y; kho\u1EA3ng nh\u1EADp ch\u1EC9 n\u1EDBi r\u1ED9ng \u0111\u01B0\u1EE3c, kh\xF4ng thu h\u1EB9p \u0111\u01B0\u1EE3c.",
    "backfill.staleUpdated": "C\u1EADp nh\u1EADt l\u1EA7n cu\u1ED1i c\xE1ch \u0111\xE2y {duration} \u2014 kh\xF4ng c\xF3 ti\u1EBFn tri\u1EC3n g\u1EA7n \u0111\xE2y.",
    // Connected inboxes (Settings → Integrations): the "manage in Settings"
    // surface the onboarding copy promises.
    "connectors.title": "H\u1ED9p th\u01B0 \u0111\xE3 k\u1EBFt n\u1ED1i",
    "connectors.sub": "C\xE1c h\u1ED9p th\u01B0 \u0111ang thu th\u1EADp v\xE0o CRM c\u1EE7a b\u1EA1n. C\u1EA7n th\xEC ng\u1EAFt k\u1EBFt n\u1ED1i h\u1ED9p n\xE0o c\u0169ng \u0111\u01B0\u1EE3c \u2014 b\u1EA3n ghi \u0111\xE3 thu th\u1EADp v\u1EABn gi\u1EEF nguy\xEAn.",
    "connectors.loading": "\u0110ang t\u1EA3i c\xE1c k\u1EBFt n\u1ED1i\u2026",
    "connectors.loadFailed": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c c\xE1c k\u1EBFt n\u1ED1i.",
    "connectors.empty": "Ch\u01B0a c\xF3 h\u1ED9p th\u01B0 n\xE0o \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i.",
    "connectors.connectCta": "K\u1EBFt n\u1ED1i m\u1ED9t h\u1ED9p th\u01B0",
    "connectors.provGmail": "Gmail",
    "connectors.provGcal": "Google Calendar",
    "connectors.provGraph": "Microsoft",
    "connectors.provImap": "H\u1ED9p th\u01B0 IMAP",
    "connectors.statusConnected": "\u0110ang thu th\u1EADp",
    "connectors.statusPending": "\u0110ang ch\u1EDD \u2014 ch\u01B0a x\xE1c nh\u1EADn l\xE0 \u0111\xE3 ch\u1EA1y",
    "connectors.statusReauth": "C\u1EA7n k\u1EBFt n\u1ED1i l\u1EA1i",
    "connectors.statusError": "L\u1ED7i \u0111\u1ED3ng b\u1ED9",
    "connectors.statusDisconnected": "\u0110\xE3 ng\u1EAFt k\u1EBFt n\u1ED1i",
    "connectors.cannotSend": "Ch\u1EC9 thu th\u1EADp \u2014 kh\xF4ng g\u1EEDi \u0111\u01B0\u1EE3c",
    "connectors.reconnectToSend": "H\xE3y k\u1EBFt n\u1ED1i l\u1EA1i h\u1ED9p th\u01B0 n\xE0y \u0111\u1EC3 g\u1EEDi t\u1EEB \u0111\xF3. H\u1ED9p th\u01B0 \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i t\u1EEB tr\u01B0\u1EDBc khi c\xF3 t\xEDnh n\u0103ng g\u1EEDi th\xEC kh\xF4ng n\xE2ng c\u1EA5p t\u1EA1i ch\u1ED7 \u0111\u01B0\u1EE3c \u2014 nh\xE0 cung c\u1EA5p ch\u1EC9 c\u1EA5p quy\u1EC1n g\u1EEDi tr\xEAn m\u1ED9t k\u1EBFt n\u1ED1i m\u1EDBi.",
    "connectors.lastSynced": "\u0110\u1ED3ng b\u1ED9 l\u1EA7n cu\u1ED1i {at}",
    "connectors.neverSynced": "\u0110ang ch\u1EDD l\u1EA7n \u0111\u1ED3ng b\u1ED9 \u0111\u1EA7u ti\xEAn",
    "connectors.nextCheck": "L\u1EA7n ki\u1EC3m tra k\u1EBF ti\u1EBFp ~{at}",
    "connectors.polled": "Ki\u1EC3m tra theo l\u1ECBch (kh\xF4ng c\xF3 \u0111\u0103ng k\xFD \u0111\u1EA9y)",
    "connectors.pushRenewal": "Gia h\u1EA1n \u0111\u1EA9y tr\u01B0\u1EDBc {at}",
    "connectors.notConfigured": "Vi\u1EC7c thu th\u1EADp th\u01B0 ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y.",
    "connectors.reconnect": "K\u1EBFt n\u1ED1i l\u1EA1i",
    "connectors.disconnect": "Ng\u1EAFt k\u1EBFt n\u1ED1i",
    "connectors.disconnectTitle": "Ng\u1EAFt k\u1EBFt n\u1ED1i h\u1ED9p th\u01B0 n\xE0y?",
    "connectors.disconnectBody": "Thao t\xE1c n\xE0y xo\xE1 th\xF4ng tin x\xE1c th\u1EF1c ch\xFAng t\xF4i \u0111\xE3 l\u01B0u cho h\u1ED9p th\u01B0. Vi\u1EC7c thu th\u1EADp d\u1EEBng ngay; m\u1ECDi th\u1EE9 \u0111\xE3 thu th\u1EADp v\u1EABn n\u1EB1m trong CRM c\u1EE7a b\u1EA1n, v\xE0 k\u1EBFt n\u1ED1i l\u1EA1i th\xEC ph\u1EA3i xin quy\u1EC1n l\u1EA7n n\u1EEFa.",
    "connectors.disconnectBodyGoogleNote": "Google c\xF3 th\u1EC3 v\u1EABn li\u1EC7t k\xEA Margince trong ph\u1EA7n quy\u1EC1n truy c\u1EADp c\u1EE7a b\xEAn th\u1EE9 ba tr\xEAn t\xE0i kho\u1EA3n c\u1EE7a b\u1EA1n \u2014 h\xE3y g\u1EE1 \u1EDF \u0111\xF3 n\u1EBFu mu\u1ED1n thu h\u1ED3i ho\xE0n to\xE0n.",
    "connectors.disconnectBodyMicrosoftNote": "Microsoft c\xF3 th\u1EC3 v\u1EABn li\u1EC7t k\xEA Margince trong s\u1ED1 \u1EE9ng d\u1EE5ng \u0111\xE3 k\u1EBFt n\u1ED1i c\u1EE7a t\xE0i kho\u1EA3n b\u1EA1n \u2014 h\xE3y g\u1EE1 \u1EDF \u0111\xF3 n\u1EBFu mu\u1ED1n thu h\u1ED3i ho\xE0n to\xE0n.",
    "connectors.errRateLimited": "Nh\xE0 cung c\u1EA5p \u0111ang h\u1EA1n ch\u1EBF t\u1ED1c \u0111\u1ED9. Vi\u1EC7c thu th\u1EADp ch\u1EA1y ch\u1EADm h\u01A1n th\u01B0\u1EDDng l\u1EC7; kh\xF4ng m\u1EA5t g\xEC c\u1EA3.",
    "connectors.errUnreachable": "Kh\xF4ng li\xEAn l\u1EA1c \u0111\u01B0\u1EE3c v\u1EDBi nh\xE0 cung c\u1EA5p. Ch\xFAng t\xF4i s\u1EBD ti\u1EBFp t\u1EE5c th\u1EED l\u1EA1i.",
    "connectors.errAuth": "Nh\xE0 cung c\u1EA5p t\u1EEB ch\u1ED1i th\xF4ng tin x\xE1c th\u1EF1c c\u1EE7a ch\xFAng t\xF4i. H\xE3y k\u1EBFt n\u1ED1i l\u1EA1i \u0111\u1EC3 ti\u1EBFp t\u1EE5c.",
    "connectors.errHistoryGone": "L\u1ECBch s\u1EED thay \u0111\u1ED5i b\xEAn nh\xE0 cung c\u1EA5p \u0111\xE3 h\u1EBFt h\u1EA1n. L\u1EA7n \u0111\u1ED3ng b\u1ED9 k\u1EBF ti\u1EBFp s\u1EBD neo l\u1EA1i t\u1EEB m\u1ED9t m\u1ED1c m\u1EDBi.",
    "connectors.errInternal": "C\xF3 tr\u1EE5c tr\u1EB7c \u1EDF ph\xEDa ch\xFAng t\xF4i. Ch\xFAng t\xF4i d\u1EEBng l\u1EA1i thay v\xEC thu th\u1EADp d\u1EEF li\u1EC7u d\u1EDF dang.",
    "connectors.errUnknown": "Vi\u1EC7c thu th\u1EADp g\u1EB7p m\u1ED9t v\u1EA5n \u0111\u1EC1 ch\u01B0a ph\xE2n lo\u1EA1i \u0111\u01B0\u1EE3c. Ch\xFAng t\xF4i s\u1EBD ti\u1EBFp t\u1EE5c th\u1EED l\u1EA1i.",
    // The OAuth return outcome (Task 2): the callback lands back on
    // #/settings/integrations/{outcome} — a dismissible inline note driven by
    // that route segment, never a claim the server hasn't confirmed.
    "connectors.oauthOk": "\u0110\xE3 k\u1EBFt n\u1ED1i. H\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n b\u1EAFt \u0111\u1EA7u thu th\u1EADp.",
    "connectors.oauthDenied": "B\u1EA1n \u0111\xE3 t\u1EEB ch\u1ED1i quy\u1EC1n truy c\u1EADp \u2014 kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i.",
    "connectors.oauthError": "Kh\xF4ng ho\xE0n t\u1EA5t \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i \u2014 h\xE3y th\u1EED l\u1EA1i.",
    // Two failures that "try again" would be wrong about: the provider refused
    // the grant (retrying the same way repeats it), and the provider's API isn't
    // enabled for this deployment (no user action can clear it).
    "connectors.oauthRejected": "Nh\xE0 cung c\u1EA5p t\u1EEB ch\u1ED1i k\u1EBFt n\u1ED1i. H\xE3y ch\u1EA5p nh\u1EADn m\u1ECDi quy\u1EC1n m\xE0 nh\xE0 cung c\u1EA5p y\xEAu c\u1EA7u, r\u1ED3i th\u1EED k\u1EBFt n\u1ED1i l\u1EA1i.",
    "connectors.oauthMisconfigured": "B\u1EA3n tri\u1EC3n khai n\xE0y ch\u01B0a ho\xE0n t\u1EA5t \u0111\u01B0\u1EE3c k\u1EBFt n\u1ED1i \u0111\xF3 \u2014 API c\u1EE7a nh\xE0 cung c\u1EA5p ch\u01B0a \u0111\u01B0\u1EE3c b\u1EADt cho b\u1EA3n n\xE0y. C\u1EA7n qu\u1EA3n tr\u1ECB vi\xEAn b\u1EADt l\xEAn; nh\u1EADt k\xFD m\xE1y ch\u1EE7 n\xEAu r\xF5 API n\xE0o.",
    "connectors.dismissOutcome": "B\u1ECF qua",
    // The always-present "Add a connection" affordance (Task 1): the empty
    // state and the roster footer share the same not-yet-connected provider
    // buttons, so the copy that names them lives once here.
    "connectors.addConnection": "Th\xEAm m\u1ED9t k\u1EBFt n\u1ED1i",
    "connectors.googleSeparateNote": "Gmail v\xE0 Google Calendar k\u1EBFt n\u1ED1i ri\xEAng.",
    "connectors.providerNotConfigured": "{provider} ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y.",
    // The inline IMAP connect form (Task 6): first-connect and reconnect for
    // the one credential provider, done in Settings instead of bouncing to
    // onboarding.
    "connectors.imapConnectCta": "K\u1EBFt n\u1ED1i m\u1ED9t h\u1ED9p th\u01B0 IMAP",
    "connectors.imapModalTitle": "K\u1EBFt n\u1ED1i m\u1ED9t h\u1ED9p th\u01B0 IMAP",
    "connectors.imapHost": "M\xE1y ch\u1EE7 IMAP",
    "connectors.imapPort": "C\u1ED5ng",
    "connectors.imapUsername": "\u0110\u1ECBa ch\u1EC9 email",
    "connectors.imapSecret": "M\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng",
    "connectors.imapMailbox": "H\u1ED9p th\u01B0",
    "connectors.imapMaxMessages": "S\u1ED1 th\u01B0 m\u1ED7i l\u1EA7n \u0111\u1ED3ng b\u1ED9",
    "connectors.imapSecretHint": "H\xE3y d\xF9ng m\u1EADt kh\u1EA9u ri\xEAng cho \u1EE9ng d\u1EE5ng. Ch\xFAng t\xF4i ni\xEAm phong m\u1EADt kh\u1EA9u v\xE0o kho kho\xE1 v\xE0 \u0111\u1ECDc th\u01B0 c\u1EE7a b\u1EA1n theo l\u1ECBch cho \u0111\u1EBFn khi b\u1EA1n ng\u1EAFt k\u1EBFt n\u1ED1i \u2014 ng\u1EAFt k\u1EBFt n\u1ED1i l\xE0 xo\xE1 lu\xF4n.",
    "connectors.imapSubmitCta": "K\u1EBFt n\u1ED1i",
    "connectors.imapLoginRejected": "H\u1ED9p th\u01B0 t\u1EEB ch\u1ED1i th\xF4ng tin \u0111\u0103ng nh\u1EADp n\xE0y. H\xE3y ki\u1EC3m tra m\xE1y ch\u1EE7, email v\xE0 m\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng.",
    "connectors.imapUnreachable": "Kh\xF4ng li\xEAn l\u1EA1c \u0111\u01B0\u1EE3c v\u1EDBi m\xE1y ch\u1EE7 th\u01B0.",
    // The Telegram connector panel (Task 17, design §9.1-§9.2): one bot
    // connects for the whole workspace — no OAuth handshake, a BotFather
    // token submitted through the same inline-form shape the IMAP connector
    // uses. Unlike the mail providers, the connection stays editable in
    // place: replacing the token goes through PATCH, never a disconnect.
    "connectors.provTelegram": "Telegram",
    "connectors.telegramTitle": "Bot Telegram",
    "connectors.telegramSub": "M\u1ED9t bot nh\u1EADn v\xE0 g\u1EEDi tin nh\u1EAFn cho c\u1EA3 t\u1ED5 ch\u1EE9c.",
    "connectors.telegramNotConfigured": "C\xE1c k\xEAnh nh\u1EAFn tin ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y.",
    "connectors.telegramConnectCta": "K\u1EBFt n\u1ED1i m\u1ED9t bot Telegram",
    "connectors.telegramEditToken": "Thay token",
    "connectors.telegramDisconnectTitle": "Ng\u1EAFt k\u1EBFt n\u1ED1i bot n\xE0y?",
    "connectors.telegramDisconnectBody": "Thao t\xE1c n\xE0y xo\xE1 token \u0111\xE3 l\u01B0u v\xE0 ng\u1EEBng ki\u1EC3m tra tin nh\u1EAFn m\u1EDBi c\u1EE7a bot. Vi\u1EC7c thu th\u1EADp v\xE0 g\u1EEDi d\u1EEBng ngay; m\u1ECDi th\u1EE9 \u0111\xE3 thu th\u1EADp v\u1EABn n\u1EB1m trong CRM c\u1EE7a b\u1EA1n.",
    "connectors.telegramModalTitle": "K\u1EBFt n\u1ED1i m\u1ED9t bot Telegram",
    "connectors.telegramEditTitle": "Thay token c\u1EE7a bot",
    "connectors.telegramBotToken": "Token bot",
    "connectors.telegramBotTokenHint": "H\xE3y d\xE1n token m\xE0 BotFather c\u1EA5p cho b\u1EA1n khi t\u1EA1o bot. Ch\xFAng t\xF4i ni\xEAm phong token v\xE0o kho kho\xE1 v\xE0 kh\xF4ng hi\u1EC3n th\u1ECB l\u1EA1i l\u1EA7n n\xE0o n\u1EEFa.",
    "connectors.telegramSubmitCta": "K\u1EBFt n\u1ED1i",
    "connectors.telegramReplaceCta": "Thay token",
    "connectors.telegramConnectedAs": "\u0110\xE3 k\u1EBFt n\u1ED1i v\u1EDBi t\u01B0 c\xE1ch @{username}.",
    // The workspace's own consumer-mail list (CAP-PARAM-5): what the shipped
    // baseline missed, and what it got wrong. Admin-curated and shared, because
    // whether a domain can name a company is a fact about the domain.
    "consumerMail.title": "T\xEAn mi\u1EC1n th\u01B0 c\xE1 nh\xE2n",
    "consumerMail.sub": "Th\u01B0 t\u1EEB m\u1ED9t h\u1ED9p th\u01B0 c\xE1 nh\xE2n v\u1EABn t\u1EA1o ra ng\u01B0\u1EDDi \u2014 ch\u1EC9 l\xE0 kh\xF4ng bao gi\u1EDD t\u1EA1o ra c\xF4ng ty. Margince c\xF3 s\u1EB5n danh s\xE1ch c\xE1c nh\xE0 cung c\u1EA5p n\xE0y; h\xE3y th\xEAm nh\u1EEFng g\xEC c\xF2n thi\u1EBFu, ho\u1EB7c l\u1EA5y l\u1EA1i m\u1ED9t t\xEAn mi\u1EC1n b\u1ECB nh\u1EADn nh\u1EA7m.",
    "consumerMail.domainLabel": "T\xEAn mi\u1EC1n",
    "consumerMail.domainPlaceholder": "provider.example",
    "consumerMail.kindLabel": "T\xEAn mi\u1EC1n n\xE0y l\xE0 g\xEC",
    "consumerMail.kind.extra": "Th\u01B0 c\xE1 nh\xE2n \u2014 kh\xF4ng bao gi\u1EDD l\xE0 c\xF4ng ty",
    "consumerMail.kind.never": "M\u1ED9t c\xF4ng ty th\u1EADt \u2014 b\u1ECF qua danh s\xE1ch c\xF3 s\u1EB5n",
    "consumerMail.add": "Th\xEAm",
    "consumerMail.remove": "G\u1EE1",
    "consumerMail.none": "Ch\u01B0a th\xEAm g\xEC. Danh s\xE1ch c\xF3 s\u1EB5n quy\u1EBFt \u0111\u1ECBnh m\u1ECDi t\xEAn mi\u1EC1n.",
    "consumerMail.adminOnly": "B\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n thay \u0111\u1ED5i danh s\xE1ch n\xE0y.",
    "consumerMail.addOnly": "B\u1EA1n c\xF3 th\u1EC3 th\xEAm t\xEAn mi\u1EC1n th\u01B0 c\xE1 nh\xE2n. Ghi \u0111\xE8 danh s\xE1ch c\xF3 s\u1EB5n v\xE0 g\u1EE1 m\u1EE5c c\u1EA7n qu\u1EA3n tr\u1ECB vi\xEAn.",
    "consumerMail.baselineTitle": "Danh s\xE1ch c\xF3 s\u1EB5n",
    "consumerMail.baselineCount": "Margince c\xF3 s\u1EB5n {total} t\xEAn mi\u1EC1n th\u01B0 c\xE1 nh\xE2n \u0111\xE3 bi\u1EBFt.",
    "consumerMail.baselineSearchLabel": "T\xECm trong danh s\xE1ch c\xF3 s\u1EB5n",
    "consumerMail.baselinePlaceholder": "gmail.com",
    "consumerMail.baselineNone": "Kh\xF4ng c\xF3 t\xEAn mi\u1EC1n c\xF3 s\u1EB5n n\xE0o kh\u1EDBp.",
    "consumerMail.baselineMore": "Hi\u1EC3n th\u1ECB {shown} \u0111\u1EA7u ti\xEAn trong {matched} k\u1EBFt qu\u1EA3.",
    "ob.s4.googleVerifying": "\u0110ang x\xE1c minh k\u1EBFt n\u1ED1i\u2026",
    "ob.s4.googleDenied": "B\u1EA1n \u0111\xE3 t\u1EEB ch\u1ED1i ch\u1EA5p thu\u1EADn c\u1EE7a Google",
    "ob.s4.googleFailed": "K\u1EBFt n\u1ED1i Google ch\u01B0a ho\xE0n t\u1EA5t",
    "ob.s4.googleRetry": "Kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c l\u01B0u. B\u1EA1n th\u1EED l\u1EA1i l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c \u2014 ho\u1EB7c k\u1EBFt n\u1ED1i qua IMAP.",
    "ob.s4.imapHost": "M\xE1y ch\u1EE7 IMAP",
    "ob.s4.imapHostPlaceholder": "imap.gmail.com",
    "ob.s4.imapPort": "C\u1ED5ng",
    "ob.s4.imapEmail": "Email",
    "ob.s4.imapPassword": "M\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng",
    "ob.s4.imapMailbox": "H\u1ED9p th\u01B0",
    "ob.s4.imapMax": "L\u1EA5y bao nhi\xEAu email g\u1EA7n \u0111\xE2y",
    "ob.s4.imapHint": "H\xE3y d\xF9ng m\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng. Ch\xFAng t\xF4i l\u01B0u n\xF3 \u0111\xE3 m\xE3 ho\xE1, v\xE0 ng\u1EAFt k\u1EBFt n\u1ED1i l\xE0 xo\xE1 lu\xF4n.",
    "ob.s4.imapConnect": "Ki\u1EC3m tra v\xE0 k\u1EBFt n\u1ED1i",
    "ob.s4.connecting": "\u0110ang k\u1EBFt n\u1ED1i an to\xE0n\u2026",
    "ob.s4.accessToggle": "Quy\u1EC1n truy c\u1EADp n\xE0y cho ph\xE9p g\xEC",
    "ob.s4.scope1Lead": "Ch\xFAng t\xF4i ch\u1EC9 \u0111\u1ECDc \u2014 kh\xF4ng l\xE0m r\u1ED1i h\u1ED9p th\u01B0.",
    "ob.s4.scope1Rest": "Email c\u1EE7a b\u1EA1n th\xE0nh contact, c\xF4ng ty v\xE0 ho\u1EA1t \u0111\u1ED9ng, \u0111\u01B0\u1EE3c thu th\u1EADp t\u1EF1 \u0111\u1ED9ng.",
    "ob.s4.scope2Lead": "Ch\xFAng t\xF4i kh\xF4ng g\u1EEDi g\xEC n\u1EBFu b\u1EA1n ch\u01B0a duy\u1EC7t.",
    "ob.s4.scope2Rest": "B\u1EA3n nh\xE1p n\u1EB1m ch\u1EDD trong h\u1ED9p ph\xEA duy\u1EC7t c\u1EE7a b\u1EA1n.",
    "ob.s4.scope3Lead": "D\u1EEF li\u1EC7u c\u1EE7a b\u1EA1n n\u1EB1m trong t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n.",
    "ob.s4.scope3Rest": "D\u1EEF li\u1EC7u l\xE0 c\u1EE7a b\u1EA1n \u2014 xu\u1EA5t ho\u1EB7c xo\xE1 s\u1EA1ch l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c.",
    "ob.s4.scope4Lead": "Ng\u1EAFt k\u1EBFt n\u1ED1i b\u1EB1ng m\u1ED9t c\xFA nh\u1EA5p.",
    "ob.s4.scope4Rest": "CRM v\u1EABn ch\u1EA1y b\xECnh th\u01B0\u1EDDng, ch\u1EC9 d\u1EEBng thu th\u1EADp.",
    "ob.s4.capturedTitle": "\u0110\xE3 k\u1EBFt n\u1ED1i h\u1ED9p th\u01B0",
    "ob.s4.capturedBody": "CRM \u0111ang t\u1EF1 d\u1EF1ng. Email m\u1EDBi hi\u1EC7n \u1EDF \u0111\xE2y khi l\u01B0\u1EE3t qu\xE9t \u0111\u1EA7u ch\u1EA1y, th\u01B0\u1EDDng trong v\xE0i ph\xFAt.",
    "ob.s4.enterCrm": "V\xE0o CRM c\u1EE7a b\u1EA1n",
    "ob.s4.connectFailed": "Kh\xF4ng k\u1EBFt n\u1ED1i \u0111\u01B0\u1EE3c h\u1ED9p th\u01B0 \u0111\xF3",
    "ob.s4.notNow": "\u0110\u1EC3 sau",
    "ob.conv.threadLabel": "Cu\u1ED9c tr\xF2 chuy\u1EC7n onboarding",
    "ob.conv.welcome": "Ch\xE0o b\u1EA1n, t\xF4i l\xE0 Margince. T\xF4i d\u1EF1ng CRM t\u1EEB nh\u1EEFng g\xEC \u0111\xE3 c\xF3, v\xE0 lu\xF4n k\xE8m ngu\u1ED3n.",
    "ob.conv.welcomeMember": "Ch\xE0o b\u1EA1n, t\xF4i l\xE0 Margince. \u0110\u1ED9i c\u1EE7a b\u1EA1n \u0111\xE3 \u0111\u01B0\u1EE3c thi\u1EBFt l\u1EADp s\u1EB5n. Hai b\u01B0\u1EDBc ng\u1EAFn n\u1EEFa l\xE0 b\u1EA1n v\xE0o \u0111\u01B0\u1EE3c.",
    "ob.conv.read.started": "\u0110ang \u0111\u1ECDc {host}. T\xECm \u0111\u01B0\u1EE3c g\xEC t\xF4i s\u1EBD b\xE1o b\u1EA1n.",
    "ob.conv.read.pages": "S\u1ED1 trang \u0111\xE3 \u0111\u1ECDc: {pages}.",
    "ob.conv.read.learnedField": "\u0110\xE3 bi\u1EBFt {field}: {value}",
    "ob.conv.read.extracting": "\u0110\xE3 duy\u1EC7t xong c\xE1c trang. Gi\u1EDD t\xF4i r\xFAt ra nh\u1EEFng g\xEC website n\xF3i v\u1EC1 c\xF4ng vi\u1EC7c kinh doanh c\u1EE7a b\u1EA1n.",
    "ob.conv.read.warning": "L\u01B0u \xFD: {warning}",
    "ob.conv.read.failed": "T\xF4i kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c website \u0111\xF3. H\xE3y th\u1EED \u0111\u1ECBa ch\u1EC9 kh\xE1c, ho\u1EB7c k\u1EC3 tr\u1EF1c ti\u1EBFp cho t\xF4i.",
    "ob.conv.read.deferred": "L\u01B0\u1EE3t \u0111\u1ECDc \u0111ang t\u1EA1m d\u1EEBng. T\xF4i s\u1EBD t\u1EF1 \u0111\u1ED9ng l\xE0m ti\u1EBFp.",
    "ob.conv.read.pollFailed": "T\xF4i m\u1EA5t k\u1EBFt n\u1ED1i gi\u1EEFa ch\u1EEBng khi \u0111ang \u0111\u1ECDc. Nh\u1EEFng g\xEC \u0111\xE3 t\xECm \u0111\u01B0\u1EE3c v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF.",
    "ob.conv.clarify.intro": "C\xF3 m\u1ED9t ch\u1ED7 c\u1EA7n b\u1EA1n quy\u1EBFt \u0111\u1ECBnh. Website n\xF3i ch\u01B0a r\xF5 \u1EDF \u0111\xE2y.",
    "ob.conv.clarify.entity": "Website n\xEAu nhi\u1EC1u h\u01A1n m\u1ED9t ph\xE1p nh\xE2n. B\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y d\xE0nh cho ph\xE1p nh\xE2n n\xE0o?",
    "ob.conv.review.ready": "T\xF4i \u0111\xE3 chu\u1EA9n b\u1ECB b\u1EA3ng \u0111\u1ED1i chi\u1EBFu. H\xE3y r\xE0 so\xE1t v\xE0 x\xE1c nh\u1EADn nh\u1EEFng ch\u1ED7 \u0111\xFAng.",
    "ob.conv.company.confirmed": "\u0110\xE3 x\xE1c nh\u1EADn h\u1ED3 s\u01A1 c\xF4ng ty. M\u1ECDi th\u1EE9 t\xF4i l\u01B0u \u0111\u1EC1u k\xE8m ngu\u1ED3n.",
    "ob.conv.manual.chosen": "T\xF4i s\u1EBD t\u1EF1 nh\u1EADp.",
    "ob.conv.voice.skipped": "T\u1EA1m b\u1ECF qua gi\u1ECDng v\u0103n.",
    "ob.conv.voice.uploadAdded": "\u0110\xE3 th\xEAm {name}.",
    "ob.conv.voice.speakerQuestion": "B\u1EA3n ghi n\xE0y c\xF3 nhi\u1EC1u ng\u01B0\u1EDDi n\xF3i. Ng\u01B0\u1EDDi n\xE0o l\xE0 b\u1EA1n? Ch\u1EC9 l\u1EDDi c\u1EE7a ch\xEDnh b\u1EA1n m\u1EDBi \u0111\u01B0\u1EE3c t\xEDnh.",
    "ob.conv.voice.speakerOptionDetail": "s\u1ED1 t\u1EEB: {words} \xB7 l\u01B0\u1EE3t n\xF3i: {turns}",
    "ob.conv.voice.guideSpeaker": "B\xEAn ph\u1EA3i \u0111ang ch\u1EDD b\u1EA1n ch\u1ECDn ng\u01B0\u1EDDi n\xF3i \u2014 h\xE3y ch\u1ECDn ng\u01B0\u1EDDi n\xE0o l\xE0 b\u1EA1n.",
    "ob.conv.voice.speakerFoot": "L\u1EF1a ch\u1ECDn n\xE0y ch\u1EC9 \xE1p d\u1EE5ng cho t\u1EC7p n\xE0y.",
    "ob.conv.voice.speakerContinue": "D\xF9ng ng\u01B0\u1EDDi n\xF3i n\xE0y",
    "ob.conv.voice.continueSkippedStatus": "T\u1EA1m b\u1ECF qua \u2014 b\u1ED5 sung sau trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.voice.continueFailedStatus": "T\u01B0 li\u1EC7u c\u1EE7a b\u1EA1n v\u1EABn an to\xE0n \u2014 th\u1EED l\u1EA1i ngay, ho\u1EB7c \u0111i ti\u1EBFp r\u1ED3i quay l\u1EA1i sau.",
    "ob.conv.voice.continueDeferredStatus": "\u1EDE \u0111\xE2y kh\xF4ng c\u1EA7n l\xE0m g\xEC \u2014 c\u1EE9 \u0111i ti\u1EBFp, ph\u1EA7n c\xF2n l\u1EA1i s\u1EBD t\u1EF1 xong.",
    "ob.conv.voice.collectAsk": "G\u1EEDi t\xF4i nh\u1EEFng g\xEC b\u1EA1n vi\u1EBFt. B\u1EA3n ghi cu\u1ED9c g\u1ECDi l\xE0 t\u1ED1t nh\u1EA5t, t\xE0i li\u1EC7u th\u01B0\u1EDDng c\u0169ng \u0111\u01B0\u1EE3c.",
    "ob.conv.voice.composer": "D\xE1n \u0111o\u1EA1n v\u0103n b\u1EA3n b\u1EA1n vi\u1EBFt v\xE0o \u0111\xE2y",
    "ob.conv.voice.dropHint": "B\u1EA1n c\u0169ng c\xF3 th\u1EC3 th\u1EA3 t\u1EC7p v\xE0o b\u1EA5t c\u1EE9 \u0111\xE2u trong cu\u1ED9c tr\xF2 chuy\u1EC7n n\xE0y.",
    "ob.conv.voice.fileSkipped": "T\xF4i kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c {name}. T\xF4i nh\u1EADn .txt, .md, .vtt, .srt ho\u1EB7c .json.",
    "ob.conv.voice.fileEmpty": "Trong {name} kh\xF4ng c\xF3 ch\u1EEF n\xE0o, n\xEAn kh\xF4ng t\xEDnh \u0111\u01B0\u1EE3c g\xEC.",
    "ob.conv.voice.reactionTranscript": "Gi\u1EEF l\u1EA1i {kept}/{total} t\u1EEB. Ch\u1EC9 l\u01B0\u1EE3t n\xF3i c\u1EE7a b\u1EA1n \u0111\u01B0\u1EE3c t\xEDnh, v\xE0 v\u0103n n\xF3i s\u1EAFc n\xE9t nh\u1EA5t.",
    "ob.conv.voice.reactionDocument": "S\u1ED1 t\u1EEB \u0111\xE3 t\xEDnh: {words}. \u1EDE \u0111\xE2y t\u1EEB n\xE0o c\u0169ng l\xE0 c\u1EE7a b\u1EA1n, n\xEAn t\xEDnh h\u1EBFt.",
    "ob.conv.voice.refusalUnattributed": "Tr\xF4ng nh\u01B0 m\u1ED9t cu\u1ED9c tr\xF2 chuy\u1EC7n, nh\u01B0ng t\xF4i kh\xF4ng r\xF5 l\u1EDDi n\xE0o c\u1EE7a b\u1EA1n, n\xEAn ch\u01B0a t\xEDnh g\xEC.",
    "ob.conv.voice.refusalSpeaker": "T\xF4i kh\xF4ng t\xECm th\u1EA5y ng\u01B0\u1EDDi n\xF3i \u0111\xF3 trong b\u1EA3n ghi. Kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c t\xEDnh.",
    "ob.conv.voice.refusalUnsupported": "T\xF4i kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c t\u1EC7p \u0111\xF3 d\u01B0\u1EDBi d\u1EA1ng v\u0103n b\u1EA3n hay b\u1EA3n ghi. Kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c t\xEDnh.",
    "ob.conv.voice.ingestFailed": "T\xF4i kh\xF4ng th\xEAm \u0111\u01B0\u1EE3c ngu\u1ED3n \u0111\xF3: {detail}",
    "ob.conv.voice.ingestUnexpected": "T\xF4i kh\xF4ng th\xEAm \u0111\u01B0\u1EE3c ngu\u1ED3n \u0111\xF3. H\xE3y th\u1EED l\u1EA1i sau gi\xE2y l\xE1t.",
    "ob.conv.voice.pasteAdd": "C\xF3, th\xEAm v\xE0o kho v\u0103n b\u1EA3n c\u1EE7a t\xF4i.",
    "ob.conv.voice.pasteDiscard": "Kh\xF4ng, b\u1ECF \u0111i.",
    "ob.conv.voice.pasteSource": "V\u0103n b\u1EA3n \u0111\xE3 d\xE1n",
    "ob.conv.voice.buildFloor": "S\u1ED1 t\u1EEB c\u1EE7a ch\xEDnh b\u1EA1n \u0111\u1EBFn gi\u1EDD: {words}. T\xF4i c\u1EA7n \xEDt nh\u1EA5t {min} t\u1EEB m\u1EDBi d\u1EF1ng \u0111\u01B0\u1EE3c.",
    "ob.conv.voice.buildNudge": "T\xF4i \u0111\xE3 \u0111\u1EE7 \u0111\u1EC3 d\u1EF1ng. T\u1EEB 4.000 t\u1EEB tr\u1EDF l\xEAn, gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n s\u1EBD s\u1EAFc n\xE9t h\u01A1n h\u1EB3n.",
    "ob.conv.voice.buildChip": "D\u1EF1ng h\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a t\xF4i",
    "ob.conv.voice.retryBuild": "D\u1EF1ng l\u1EA1i l\u1EA7n n\u1EEFa",
    "ob.conv.voice.buildPollFailed": "T\xF4i m\u1EA5t k\u1EBFt n\u1ED1i trong l\xFAc d\u1EF1ng. V\u0103n b\u1EA3n c\u1EE7a b\u1EA1n v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF; h\xE3y d\u1EF1ng l\u1EA1i l\u1EA7n n\u1EEFa.",
    "ob.conv.voice.statusBuilding": "\u0110ang d\u1EF1ng h\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    "ob.conv.voice.resultTitle": "\u0110\xE2y l\xE0 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n, b\u1EB1ng ch\xEDnh l\u1EDDi b\u1EA1n.",
    "ob.conv.voice.resultLoading": "\u0110ang t\u1EA3i nh\u1EEFng g\xEC l\u1EA7n d\u1EF1ng h\u1ECDc \u0111\u01B0\u1EE3c.",
    "ob.conv.voice.resultEmpty": "L\u1EA7n d\u1EF1ng \u0111\xE3 xong, nh\u01B0ng ch\u01B0a c\xF3 g\xEC \u0111\u1EC3 hi\u1EC3n th\u1ECB. B\u1EA1n c\xF3 th\u1EC3 r\xE0 so\xE1t trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.voice.candidateNote": "B\u1EA3n n\xE0y c\u1EA7n b\u1EA1n r\xE0 so\xE1t tr\u01B0\u1EDBc khi c\xF3 hi\u1EC7u l\u1EF1c. B\u1EA1n c\xF3 th\u1EC3 duy\u1EC7t trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.voice.artifactTitle": "Kho v\u0103n b\u1EA3n gi\u1ECDng v\u0103n",
    "ob.conv.voice.artifactBody": "\u1EDE \u0111\xE2y ch\u1EC9 l\u1EDDi c\u1EE7a ch\xEDnh b\u1EA1n \u0111\u01B0\u1EE3c t\xEDnh. M\u1ECDi con s\u1ED1 \u0111\u1EC1u l\u1EA5y t\u1EEB m\xE1y ch\u1EE7 sau khi \u0111\xE3 l\u1ECDc theo ng\u01B0\u1EDDi n\xF3i.",
    "ob.conv.voice.artifactEmpty": "Ch\u01B0a thu \u0111\u01B0\u1EE3c g\xEC. H\xE3y \u0111\xEDnh k\xE8m m\u1ED9t b\u1EA3n ghi ho\u1EB7c m\u1ED9t \u0111o\u1EA1n v\u0103n b\u1EA3n b\u1EA1n vi\u1EBFt.",
    "ob.conv.voice.meterWords": "T\u1EEB c\u1EE7a ch\xEDnh b\u1EA1n: {words} / {target}",
    "ob.conv.voice.meterBand": "Ch\u1EA5t l\u01B0\u1EE3ng: {band}",
    "ob.conv.voice.manifestKept": "Gi\u1EEF {kept} / {total} t\u1EEB",
    "ob.conv.voice.manifestWords": "{words} t\u1EEB",
    "ob.conv.voice.registerMix": "V\u0103n phong: {mix}",
    "ob.conv.voice.stageTitle": "Ti\u1EBFn \u0111\u1ED9 d\u1EF1ng",
    "ob.conv.corpus.words": "S\u1ED1 t\u1EEB c\u1EE7a ch\xEDnh b\u1EA1n trong kho v\u0103n b\u1EA3n hi\u1EC7n t\u1EA1i: {words}.",
    "ob.conv.corpus.band": "Ch\u1EA5t l\u01B0\u1EE3ng kho v\u0103n b\u1EA3n \u0111\xE3 l\xEAn m\u1EE9c {band}.",
    "ob.conv.build.snapshot": "\u0110ang ch\u1ED1t kho v\u0103n b\u1EA3n c\u1EE7a b\u1EA1n.",
    "ob.conv.build.extract": "\u0110ang t\xECm nh\u1EEFng n\xE9t vi\u1EBFt \u0111\u1EB7c tr\u01B0ng c\u1EE7a b\u1EA1n.",
    "ob.conv.build.evaluate": "\u0110ang th\u1EED b\u1EA3n nh\xE1p tr\xEAn c\xE1c m\u1EABu \u0111\u1EC3 ri\xEAng.",
    "ob.conv.build.activate": "\u0110ang k\xEDch ho\u1EA1t h\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n.",
    "ob.conv.build.succeeded": "H\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng.",
    "ob.conv.build.deferred": "L\u1EA7n d\u1EF1ng \u0111ang x\u1EBFp h\xE0ng ch\u1EDD h\u1EA1n m\u1EE9c. Vi\u1EC7c d\u1EF1ng s\u1EBD t\u1EF1 ch\u1EA1y.",
    "ob.conv.build.failed": "L\u1EA7n d\u1EF1ng ch\u01B0a xong. V\u0103n b\u1EA3n c\u1EE7a b\u1EA1n v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF v\xE0 b\u1EA1n th\u1EED l\u1EA1i l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c.",
    "ob.conv.recap": "\u0110\xE2y l\xE0 nh\u1EEFng g\xEC CRM c\u1EE7a b\u1EA1n bi\u1EBFt l\xFAc n\xE0y, m\u1ED7i m\u1EE5c \u0111\u1EC1u k\xE8m ngu\u1ED3n.",
    "ob.conv.consent": "B\u01B0\u1EDBc cu\u1ED1i: t\xF4i \u0111\u01B0\u1EE3c thu th\u1EADp g\xEC, v\xE0 cho m\u1EE5c \u0111\xEDch n\xE0o? M\u1EB7c \u0111\u1ECBnh kh\xF4ng b\u1EADt g\xEC c\u1EA3.",
    "ob.conv.done": "Thi\u1EBFt l\u1EADp xong. CRM c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng.",
    "ob.conv.composer": "H\u1ECFi t\xF4i, ho\u1EB7c d\xE1n \u0111\u1ECBa ch\u1EC9 website c\u1EE7a b\u1EA1n",
    "ob.conv.clarify.question": "{question}",
    "ob.conv.clarify.optionDetail": "{detail}",
    "ob.conv.clarify.dismiss": "B\u1ECF qua ph\u1EA7n n\xE0y \u2014 t\xF4i s\u1EBD t\u1EF1 \u0111\u1EB7t",
    "ob.conv.clarify.keepMine": "Gi\u1EEF gi\xE1 tr\u1ECB c\u1EE7a t\xF4i",
    "ob.conv.review.skipped": "B\u1EA1n \u0111\xE3 b\u1ECF qua: {fields}. S\u1EEDa l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c.",
    "ob.conv.clarify.applyFailed": "T\xF4i kh\xF4ng ghi nh\u1EADn \u0111\u01B0\u1EE3c l\u1EF1a ch\u1ECDn \u0111\xF3: {detail} H\xE3y ch\u1ECDn l\u1EA1i.",
    "ob.conv.clarify.applyMissing": "M\xE1y ch\u1EE7 ch\u01B0a x\xE1c nh\u1EADn l\u1EF1a ch\u1ECDn \u0111\xF3. H\xE3y ch\u1ECDn l\u1EA1i.",
    "ob.conv.loadFailed": "T\xF4i kh\xF4ng ki\u1EC3m tra \u0111\u01B0\u1EE3c thi\u1EBFt l\u1EADp c\u1EE7a b\u1EA1n. H\xE3y th\u1EED l\u1EA1i.",
    "ob.conv.retry": "Th\u1EED l\u1EA1i",
    "ob.conv.connect.persistFailed": "T\xF4i kh\xF4ng ghi nh\u1EADn \u0111\u01B0\u1EE3c b\u01B0\u1EDBc k\u1EBFt th\xFAc. H\xE3y th\u1EED l\u1EA1i.",
    "ob.conv.review.title": "\u0110\xE2y l\xE0 t\u1EA5t c\u1EA3 nh\u1EEFng g\xEC t\xF4i t\xECm \u0111\u01B0\u1EE3c. H\xE3y s\u1EEDa l\u1EA1i gi\xFAp t\xF4i.",
    "ob.conv.review.showMore": "Xem to\xE0n v\u0103n",
    "ob.conv.review.showLess": "Thu g\u1ECDn",
    "ob.conv.review.continue": "Ti\u1EBFp t\u1EE5c",
    "ob.conv.review.progressLabel": "S\u1ED1 tr\u01B0\u1EDDng b\u1EAFt bu\u1ED9c \u0111\xE3 \u0111i\u1EC1n",
    "ob.conv.review.requiredRemaining.one": "C\xF2n {count} tr\u01B0\u1EDDng c\u1EA7n \u0111i\u1EC1n tr\u01B0\u1EDBc khi ti\u1EBFp t\u1EE5c",
    "ob.conv.review.requiredRemaining.other": "C\xF2n {count} tr\u01B0\u1EDDng c\u1EA7n \u0111i\u1EC1n tr\u01B0\u1EDBc khi ti\u1EBFp t\u1EE5c",
    "ob.conv.review.requiredDone": "Kh\xF4ng c\xF2n thi\u1EBFu g\xEC \u2014 b\u1EA1n ti\u1EBFp t\u1EE5c \u0111\u01B0\u1EE3c.",
    "ob.conv.review.confirmQuestionOpen": "V\u1EABn c\xF2n m\u1ED9t quy\u1EBFt \u0111\u1ECBnh ch\u01B0a tr\u1EA3 l\u1EDDi. H\xE3y tr\u1EA3 l\u1EDDi \u0111\u1EC3 ti\u1EBFp t\u1EE5c.",
    "ob.conv.triage.stateRequired": "b\u1EAFt bu\u1ED9c, v\u1EABn tr\u1ED1ng",
    "ob.conv.triage.stateEmpty": "tr\u1ED1ng",
    "ob.conv.triage.stateTyped": "b\u1EA1n t\u1EF1 nh\u1EADp",
    "ob.conv.triage.stateStored": "t\u1EEB h\u1ED3 s\u01A1 c\u1EE7a b\u1EA1n",
    "ob.conv.triage.stateQuoted": "\u0111\u1ECDc t\u1EEB trang th\xF4ng tin ph\xE1p l\xFD c\u1EE7a b\u1EA1n",
    "ob.conv.triage.emptyHint": "Kh\xF4ng th\u1EA5y tr\xEAn website c\u1EE7a b\u1EA1n. B\u1EA1n t\u1EF1 b\u1ED5 sung.",
    "ob.conv.triage.legalNotPublished": "Kh\xF4ng \u0111\u01B0\u1EE3c n\xEAu tr\xEAn trang th\xF4ng tin ph\xE1p l\xFD c\u1EE7a b\u1EA1n. B\u1EA1n t\u1EF1 b\u1ED5 sung.",
    "ob.conv.triage.legalNotChecked": "T\xF4i kh\xF4ng t\xECm th\u1EA5y trang th\xF4ng tin ph\xE1p l\xFD n\xE0o tr\xEAn website c\u1EE7a b\u1EA1n \u0111\u1EC3 \u0111\u1ED1i chi\u1EBFu. B\u1EA1n t\u1EF1 b\u1ED5 sung.",
    "ob.conv.triage.legalUnpicked": "Trang th\xF4ng tin ph\xE1p l\xFD c\u1EE7a b\u1EA1n n\xEAu nhi\u1EC1u h\u01A1n m\u1ED9t c\xF4ng ty. H\xE3y ch\u1ECDn c\xF4ng ty c\u1EE7a b\u1EA1n v\xE0 t\xF4i s\u1EBD \u0111i\u1EC1n v\xE0o \u0111\xE2y.",
    "ob.conv.triage.omittedLabel": "B\u1ECF tr\u1ED1ng, kh\xF4ng \u0111o\xE1n",
    "ob.conv.triage.omittedField": "{field}: {reason}",
    "ob.conv.triage.mapLabel": "Nh\u1EA3y t\u1EDBi m\u1ED9t m\u1EE5c",
    "ob.conv.triage.sectionBlocking": "{count} m\u1EE5c c\u1EA7n c\xF3 \u0111\u1EC3 ti\u1EBFp t\u1EE5c",
    "ob.conv.triage.sectionAdvisory": "{count} m\u1EE5c n\xEAn xem l\u1EA1i",
    "ob.conv.triage.blockingHead": "C\u1EA7n c\xF3 \u0111\u1EC3 ti\u1EBFp t\u1EE5c",
    "ob.conv.triage.advisoryHead": "N\xEAn xem l\u1EA1i",
    "ob.conv.triage.sectionSettled": "\u1EDE \u0111\xE2y kh\xF4ng c\xF2n g\xEC t\u1ED3n \u0111\u1ECDng",
    "ob.conv.triage.sectionMore": "+{count} n\u1EEFa",
    "ob.conv.triage.restTitle": "Th\xF4ng tin n\u1EC1n, kh\xF4ng ph\u1EA3i vi\u1EC7c c\u1EA7n l\xE0m",
    "ob.conv.triage.looksSolid": "Tr\xF4ng \u1ED5n \xB7 {count}",
    "ob.conv.triage.companyWebsite": "Website",
    "ob.conv.triage.sourceCount": "{count} ngu\u1ED3n",
    "ob.conv.triage.peopleLabel": "Ng\u01B0\u1EDDi",
    "ob.conv.triage.peopleCount": "t\xECm \u0111\u01B0\u1EE3c {count}",
    "ob.conv.triage.peopleEmpty": "Kh\xF4ng t\xECm th\u1EA5y ng\u01B0\u1EDDi n\xE0o tr\xEAn website c\u1EE7a b\u1EA1n.",
    "ob.conv.triage.factsLabel": "D\u1EEF ki\u1EC7n",
    "ob.conv.triage.factsCount": "t\xECm \u0111\u01B0\u1EE3c {count}",
    "ob.rail.spend": "Token cho thi\u1EBFt l\u1EADp n\xE0y",
    "ob.rail.tokensUnit": "tok",
    "ob.conv.scene.step": "B\u01B0\u1EDBc {n} / {m} \xB7 {label}",
    "ob.conv.scene.detour": "R\u1EBD ngang m\u1ED9t ch\xFAt",
    "ob.conv.scene.decisionSub": "Website c\u1EE7a b\u1EA1n n\xEAu nhi\u1EC1u ph\xE1p nh\xE2n. Ph\xE1p nh\xE2n b\u1EA1n ch\u1ECDn s\u1EBD in tr\xEAn m\u1ECDi ho\xE1 \u0111\u01A1n.",
    "ob.conv.scene.continue": "Ti\u1EBFp t\u1EE5c",
    "ob.conv.scene.candidates": "{count} ph\u01B0\u01A1ng \xE1n",
    "ob.conv.connect.sceneTitle": "K\u1EBFt n\u1ED1i c\xE1c t\xE0i kho\u1EA3n c\u1EE7a b\u1EA1n.",
    "ob.conv.connect.sceneSub": "T\xF4i d\u1EF1ng contact, c\xF4ng ty v\xE0 l\u1ECBch s\u1EED t\u1EEB nh\u1EEFng g\xEC \u0111\xE3 c\xF3 trong h\u1ED9p th\u01B0.",
    "ob.conv.connect.mailboxTitle": "H\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n",
    "ob.conv.connect.mailboxHint": "H\xE3y ch\u1ECDn m\u1ED9t. Contact, c\xF4ng ty v\xE0 l\u1ECBch s\u1EED c\u1EE7a b\u1EA1n \u0111\u1EC1u \u0111\u1EBFn t\u1EEB \u0111\xE2y.",
    "ob.conv.connect.networkTitle": "M\u1EA1ng l\u01B0\u1EDBi quan h\u1EC7 c\u1EE7a b\u1EA1n",
    "ob.conv.connect.networkHint": "Kh\xF4ng b\u1EAFt bu\u1ED9c nh\u01B0ng \u0111\xE1ng l\xE0m. Bi\u1EBFn nh\u1EEFng ng\u01B0\u1EDDi b\u1EA1n quen th\xE0nh t\xE0i kho\u1EA3n v\xE0 theo d\xF5i \u0111\u1EC3 b\u1EAFt t\xEDn hi\u1EC7u.",
    "ob.conv.connect.required": "b\u1EAFt bu\u1ED9c",
    "ob.conv.connect.recommended": "n\xEAn c\xF3",
    "ob.conv.connect.gmailBrings": "Email, danh b\u1EA1 v\xE0 l\u1ECBch t\u1EEB Google",
    "ob.conv.connect.microsoftBrings": "Email, danh b\u1EA1 v\xE0 l\u1ECBch qua Graph API",
    "ob.conv.connect.imapBrings": "M\xE1y ch\u1EE7 th\u01B0 b\u1EA5t k\u1EF3 kh\xE1c, d\xF9ng m\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng",
    "ob.conv.connect.linkedinAuth": "\u0110\u01B0\u1EDDng d\u1EABn h\u1ED3 s\u01A1, ch\u1EC9 \u0111\u1ECDc",
    "ob.conv.connect.scopeGoogle": "OAuth, ph\u1EA1m vi \u0111\u1ECDc v\xE0 g\u1EEDi",
    "ob.conv.connect.scopeMicrosoft": "OAuth, Graph API",
    "ob.conv.connect.scopeImap": "Nh\xE0 cung c\u1EA5p kh\xE1c b\u1EA5t k\u1EF3, m\u1EADt kh\u1EA9u \u1EE9ng d\u1EE5ng",
    "ob.conv.connect.connectCta": "k\u1EBFt n\u1ED1i \u2192",
    "ob.conv.connect.connectedCta": "\u0111\xE3 k\u1EBFt n\u1ED1i",
    "ob.conv.connect.blockedCard": "B\u1EA1n \u0111\xE3 ch\u1ECDn m\u1ED9t h\u1ED9p th\u01B0 r\u1ED3i. H\xE3y ng\u1EAFt k\u1EBFt n\u1ED1i trong C\xE0i \u0111\u1EB7t n\u1EBFu mu\u1ED1n \u0111\u1ED5i.",
    "ob.conv.connect.guaranteesToggle": "K\u1EBFt n\u1ED1i th\xEC th\u1EF1c s\u1EF1 l\xE0m g\xEC",
    "ob.conv.connect.railPromise": "Ch\xFAng t\xF4i ch\u1EC9 \u0111\u1ECDc, v\xE0 kh\xF4ng g\u1EEDi g\xEC n\u1EBFu b\u1EA1n ch\u01B0a duy\u1EC7t.",
    "ob.conv.connect.dialogHeadlineAccess": "C\u1EA7n quy\u1EC1n truy c\u1EADp {name}",
    "ob.conv.connect.dialogHeadlineImap": "K\u1EBFt n\u1ED1i m\xE1y ch\u1EE7 th\u01B0 c\u1EE7a b\u1EA1n",
    "ob.conv.connect.dialogIntro": "{brings}. T\xF4i \u0111\u1ECDc m\u1ED9t l\u1EA7n \u0111\u1EC3 d\u1EF1ng contact v\xE0 l\u1ECBch s\u1EED c\u1EE7a b\u1EA1n, r\u1ED3i gi\u1EEF \u0111\u1ED3ng b\u1ED9 v\u1EC1 sau.",
    "ob.conv.connect.dialogClose": "\u0110\xF3ng",
    "ob.conv.connect.linkedinName": "LinkedIn",
    "ob.conv.connect.linkedinConnected": "\u0110\xE3 k\u1EBFt n\u1ED1i",
    "ob.conv.connect.linkedinSkippedNote": "\u0110\xE3 b\u1ECF qua: b\u1ED5 sung sau trong C\xE0i \u0111\u1EB7t",
    "ob.conv.connect.rosterFailedTitle": "Kh\xF4ng ki\u1EC3m tra \u0111\u01B0\u1EE3c h\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n",
    "ob.conv.connect.rosterFailedBody": "C\xF3 tr\u1EE5c tr\u1EB7c khi t\u1EA3i tr\u1EA1ng th\xE1i k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n. H\xE3y th\u1EED l\u1EA1i tr\u01B0\u1EDBc khi ch\u1ECDn nh\xE0 cung c\u1EA5p.",
    "ob.conv.voice.sceneTitle": "D\u1EA1y t\xF4i c\xE1ch b\u1EA1n vi\u1EBFt.",
    "ob.conv.voice.sceneSub": "CRM n\xE0y so\u1EA1n m\u1ECDi email b\u1EB1ng l\u1EDDi c\u1EE7a b\u1EA1n, v\xE0 kh\xF4ng g\u1EEDi g\xEC cho \u0111\u1EBFn khi b\u1EA1n duy\u1EC7t.",
    "ob.conv.voice.heroBody": "Margince h\u1ECDc gi\u1ECDng, nh\u1ECBp v\xE0 c\xE1ch d\xF9ng t\u1EEB t\u1EEB ch\xEDnh b\xE0i b\u1EA1n vi\u1EBFt, kh\xF4ng c\u1EE7a ai kh\xE1c.",
    "ob.conv.voice.whyToggle": "V\xEC sao \u0111i\u1EC1u n\xE0y quan tr\u1ECDng",
    "ob.conv.voice.dropTitle": "Th\u1EA3 b\xE0i vi\u1EBFt c\u1EE7a b\u1EA1n v\xE0o \u0111\xE2y",
    "ob.conv.voice.dropSub": "Email \u0111\xE3 g\u1EEDi l\xE0 h\u1EE3p nh\u1EA5t, v\xEC \u0111\xF3 l\xE0 l\xFAc b\u1EA1n vi\u1EBFt khi \u0111ang mu\u1ED1n m\u1ED9t \u0111i\u1EC1u g\xEC \u0111\xF3.",
    "ob.conv.voice.browse": "Ch\u1ECDn t\u1EC7p",
    "ob.conv.voice.pasteInstead": "D\xE1n v\u0103n b\u1EA3n thay v\xEC t\u1EA3i t\u1EC7p",
    "ob.conv.voice.sourcesTitle": "Ngu\u1ED3n",
    "ob.conv.voice.meterLabel": "Ti\u1EBFn \u0111\u1ED9 t\u1EDBi m\u1EE9c t\u1ED1i thi\u1EC3u {min} t\u1EEB",
    "ob.conv.voice.meterProgress": "{words} / {min} t\u1EEB",
    "ob.conv.voice.meterReady": "{words} t\u1EEB \u2014 \u0111\u1EE7 \u0111\u1EC3 d\u1EF1ng. Th\xEAm n\u1EEFa v\u1EABn s\u1EAFc n\xE9t h\u01A1n.",
    "ob.conv.voice.footReady": "Hu\u1EA5n luy\u1EC7n m\u1EA5t kho\u1EA3ng m\u1ED9t ph\xFAt. B\u1EA1n s\u1EBD xem m\u1ED9t m\u1EABu tr\u01B0\u1EDBc khi c\xF3 g\xEC \u0111\u01B0\u1EE3c l\u01B0u.",
    "ob.conv.voice.footFloor": "T\u1ED1i thi\u1EC3u {min} t\u1EEB. D\u01B0\u1EDBi m\u1EE9c \u0111\xF3, m\xF4 h\xECnh ch\u1EC9 ch\xE9p l\u1EA1i c\xE1ch d\xF9ng t\u1EEB.",
    "ob.conv.voice.buildingTitle": "\u0110ang h\u1ECDc gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    "ob.conv.voice.buildingMeta": "{words} t\u1EEB, {sources} ngu\u1ED3n",
    "ob.conv.voice.resultSub": "H\xE3y \u0111\u1ECDc m\u1EABu tr\u01B0\u1EDBc. Th\u1EA5y \u0111\xFAng th\xEC x\xE1c nh\u1EADn. Th\u1EA5y l\u1EC7ch th\xEC th\xEAm ngu\u1ED3n v\xE0 t\xF4i d\u1EF1ng l\u1EA1i.",
    "ob.conv.voice.resultSubNoSample": "Kho v\u0103n b\u1EA3n c\xF2n nh\u1ECF n\xEAn ch\u01B0a c\xF3 b\u1EA3n nh\xE1p m\u1EABu. \u0110\xE2y l\xE0 \u0111i\u1EC1u l\u1EA7n d\u1EF1ng h\u1ECDc \u0111\u01B0\u1EE3c. H\xE3y th\xEAm ngu\u1ED3n.",
    "ob.conv.voice.resultContinue": "\u0110\xFAng gi\u1ECDng c\u1EE7a t\xF4i",
    "ob.conv.voice.sampleEyebrow": "Ch\u1EC9 l\xE0 m\u1EABu, ch\u01B0a g\u1EEDi",
    "ob.conv.voice.sampleAnother": "T\xECnh hu\u1ED1ng kh\xE1c",
    "ob.conv.voice.sampleSubjectLabel": "Ti\xEAu \u0111\u1EC1",
    "ob.conv.voice.sampleWhyTag": "V\xEC sao",
    "ob.conv.voice.dimensionsTitle": "C\xE1c chi\u1EC1u \u0111\xE3 \u0111o",
    "ob.conv.voice.dimensionsCount": "\u0110\xE3 \u0111o: {count}",
    "ob.conv.voice.dimSentenceName": "\u0110\u1ED9 d\xE0i c\xE2u",
    "ob.conv.voice.dimSentencePoleLow": "C\xF4 \u0111\u1ECDng",
    "ob.conv.voice.dimSentencePoleHigh": "Chi ti\u1EBFt",
    "ob.conv.voice.dimSentenceMeasured": "\u0110\xE3 \u0111o",
    "ob.conv.voice.dimSentenceEvidence": "Trung b\xECnh {count} t\u1EEB m\u1ED7i c\xE2u.",
    "ob.conv.scene.evidence": "b\u1EB1ng ch\u1EE9ng",
    "ob.conv.scene.hideEvidence": "\u1EA9n b\u1EB1ng ch\u1EE9ng",
    "ob.conv.scene.whyThis": "T\xF4i \u0111\xE3 \u0111\u1ECDc \u0111\u01B0\u1EE3c g\xEC",
    "ob.conv.scene.foundOn": "T\xECm th\u1EA5y t\u1EA1i",
    "ob.conv.guide.decision": "T\xF4i c\u1EA7n b\u1EA1n quy\u1EBFt \u0111\u1ECBnh m\u1ED9t vi\u1EC7c: {question} N\u1ED9i dung n\u1EB1m b\xEAn ph\u1EA3i, k\xE8m b\u1EB1ng ch\u1EE9ng cho t\u1EEBng ph\u01B0\u01A1ng \xE1n.",
    "ob.conv.guide.reviewBlocked.one": "Ph\u1EA7n r\xE0 so\xE1t c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng \u1EDF b\xEAn ph\u1EA3i. C\xF2n {count} tr\u01B0\u1EDDng ch\u1EB7n vi\u1EC7c x\xE1c nh\u1EADn.",
    "ob.conv.guide.reviewBlocked.other": "Ph\u1EA7n r\xE0 so\xE1t c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng \u1EDF b\xEAn ph\u1EA3i. C\xF2n {count} tr\u01B0\u1EDDng ch\u1EB7n vi\u1EC7c x\xE1c nh\u1EADn.",
    "ob.conv.guide.reviewAdvisory.one": "Ph\u1EA7n r\xE0 so\xE1t c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng \u1EDF b\xEAn ph\u1EA3i. Kh\xF4ng c\xF3 g\xEC ch\u1EB7n b\u1EA1n; c\xF3 {count} ch\u1ED7 n\xEAn xem l\u1EA1i.",
    "ob.conv.guide.reviewAdvisory.other": "Ph\u1EA7n r\xE0 so\xE1t c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng \u1EDF b\xEAn ph\u1EA3i. Kh\xF4ng c\xF3 g\xEC ch\u1EB7n b\u1EA1n; c\xF3 {count} ch\u1ED7 n\xEAn xem l\u1EA1i.",
    "ob.conv.guide.reviewClean": "Ph\u1EA7n r\xE0 so\xE1t c\u1EE7a b\u1EA1n \u0111\xE3 s\u1EB5n s\xE0ng \u1EDF b\xEAn ph\u1EA3i. Tr\xF4ng \u1ED5n c\u1EA3, b\u1EA1n xem l\u1EA1i tu\u1EF3 \xFD r\u1ED3i x\xE1c nh\u1EADn khi s\u1EB5n s\xE0ng.",
    "ob.conv.guide.attentionHeading": "Nh\u1EEFng m\u1EE5c n\xE0y c\u1EA7n b\u1EA1n x\u1EED l\xFD",
    "ob.conv.guide.attentionGroup.blocking": "C\u1EA7n c\xF3 tr\u01B0\u1EDBc khi ti\u1EBFp t\u1EE5c",
    "ob.conv.guide.attentionGroup.decisions": "C\u1EA7n m\u1ED9t quy\u1EBFt \u0111\u1ECBnh",
    "ob.conv.guide.attentionGroup.advisory": "N\xEAn xem l\u1EA1i",
    "ob.conv.guide.attentionStatus.blocks": "c\u1EA7n c\xF3 \u0111\u1EC3 ti\u1EBFp t\u1EE5c",
    "ob.conv.guide.attentionStatus.empty": "v\u1EABn tr\u1ED1ng",
    "ob.conv.guide.attentionStatus.decision": "c\u1EA7n m\u1ED9t quy\u1EBFt \u0111\u1ECBnh",
    "ob.conv.guide.attentionStatus.check": "n\xEAn xem l\u1EA1i",
    "ob.conv.activity.steps": "{count} b\u01B0\u1EDBc",
    "ob.conv.showField": "Cho t\xF4i xem",
    "ob.conv.review.editDirectly": "S\u1EEDa tr\u1EF1c ti\u1EBFp t\u1EEBng tr\u01B0\u1EDDng",
    "ob.conv.review.backToDossier": "Quay l\u1EA1i t\u1EADp h\u1ED3 s\u01A1",
    "ob.conv.review.proposalFallback": "T\xF4i kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c b\u1EA3ng \u0111\u1ED1i chi\u1EBFu \u0111\xE3 chu\u1EA9n b\u1ECB. H\xE3y r\xE0 so\xE1t tr\u1EF1c ti\u1EBFp nh\u1EEFng g\xEC t\xF4i \u0111\u1ECDc \u0111\u01B0\u1EE3c; tr\u01B0\u1EDDng n\xE0o c\u0169ng gi\u1EEF ngu\u1ED3n c\u1EE7a m\xECnh.",
    "ob.conv.review.confirmFailed": "T\xF4i ch\u01B0a l\u01B0u \u0111\u01B0\u1EE3c: {detail} H\xE3y s\u1EEDa r\u1ED3i ch\u1EA5p nh\u1EADn l\u1EA1i.",
    "ob.conv.review.confirmVersionSkew": "Ph\u1EA7n r\xE0 so\xE1t v\u1EEBa nh\u1EADn th\xF4ng tin m\u1EDBi h\u01A1n. H\xE3y xem qua r\u1ED3i b\u1EA5m Ti\u1EBFp t\u1EE5c l\u1EA7n n\u1EEFa.",
    "ob.conv.review.confirmVersionSkewStuck": "Ch\u01B0a c\xF3 g\xEC \u0111\u1ED5i, n\xEAn b\u1EA5m Ti\u1EBFp t\u1EE5c v\u1EABn h\u1ECFng. H\xE3y xem l\u1EA1i ho\u1EB7c th\u1EED l\u1EA1i sau gi\xE2y l\xE1t.",
    "ob.conv.review.confirmNotReady": "L\u01B0\u1EE3t \u0111\u1ECDc n\xE0y ch\u01B0a c\xF3 b\u1EA3n nh\xE1p \u0111\u1EC3 x\xE1c nh\u1EADn. H\xE3y ch\u1EDD \u0111\u1ECDc xong ho\u1EB7c b\u1EAFt \u0111\u1EA7u l\u01B0\u1EE3t m\u1EDBi.",
    "ob.conv.review.confirmCheckFailed": "L\u01B0\u1EE3t \u0111\u1ECDc \u0111\xE3 \u0111\u01B0\u1EE3c x\xE1c nh\u1EADn, nh\u01B0ng t\xF4i kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c c\xF4ng ty \u0111\xF3. Th\u1EED l\u1EA1i sau.",
    "ob.conv.artifact.empty": "Ch\u01B0a \u0111\u1ECDc \u0111\u01B0\u1EE3c g\xEC. H\xE3y \u0111\u01B0a t\xF4i m\u1ED9t website v\xE0 khung n\xE0y s\u1EBD \u0111\u1EA7y l\xEAn b\u1EB1ng c\xE1c ph\xE1t hi\u1EC7n c\xF3 d\u1EABn ngu\u1ED3n.",
    "ob.conv.results.continue": "Ti\u1EBFp t\u1EE5c",
    "ob.conv.results.artifactTitle": "T\xF3m t\u1EAFt thi\u1EBFt l\u1EADp",
    "ob.conv.results.artifactBody": "Nh\u1EEFng g\xEC CRM c\u1EE7a b\u1EA1n kh\u1EDFi \u0111\u1EA7u. \u1EDE \u0111\xE2y kh\xF4ng c\xF3 g\xEC n\xF3i qu\xE1 so v\u1EDBi th\u1EF1c t\u1EBF \u0111\xE3 x\u1EA3y ra.",
    "ob.conv.results.company": "\u0110\xE3 x\xE1c nh\u1EADn h\u1ED3 s\u01A1 c\xF4ng ty cho {name}. M\u1ECDi th\u1EE9 \u0111\u01B0\u1EE3c l\u01B0u \u0111\u1EC1u k\xE8m ngu\u1ED3n.",
    "ob.conv.results.companyUnsaved": "Th\xF4ng tin c\xF4ng ty c\u1EE7a b\u1EA1n ch\u01B0a \u0111\u01B0\u1EE3c l\u01B0u. B\u1EA1n c\xF3 th\u1EC3 ho\xE0n t\u1EA5t sau trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.results.voiceBuilt": "H\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n \u0111\xE3 d\u1EF1ng xong. B\u1EA3n nh\xE1p s\u1EBD nghe ra gi\u1ECDng b\u1EA1n.",
    "ob.conv.results.voiceSkipped": "Ch\u01B0a c\xF3 h\u1ED3 s\u01A1 gi\u1ECDng v\u0103n. B\u1EA3n nh\xE1p d\xF9ng gi\u1ECDng kh\u1EDFi \u0111\u1EA7u trung t\xEDnh, v\xE0 b\u1EA1n c\xF3 th\u1EC3 d\u1EF1ng gi\u1ECDng c\u1EE7a m\xECnh sau trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.recap.back": "Ch\xE0o b\u1EA1n quay l\u1EA1i. \u0110\xE2y l\xE0 t\xECnh h\xECnh hi\u1EC7n t\u1EA1i.",
    "ob.conv.recap.company": "H\u1ED3 s\u01A1 c\xF4ng ty {name} c\u1EE7a b\u1EA1n \u0111\xE3 \u0111\u01B0\u1EE3c x\xE1c nh\u1EADn.",
    "ob.conv.recap.companyUnsaved": "Th\xF4ng tin c\xF4ng ty c\u1EE7a b\u1EA1n ch\u01B0a \u0111\u01B0\u1EE3c l\u01B0u. B\u1EA1n c\xF3 th\u1EC3 ho\xE0n t\u1EA5t trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.recap.voiceBuilt": "H\u1ED3 s\u01A1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n \u0111\xE3 d\u1EF1ng xong. B\u1EA3n nh\xE1p c\xF3 th\u1EC3 nghe ra gi\u1ECDng b\u1EA1n.",
    "ob.conv.recap.voiceSkipped": "B\u1EA1n \u0111\xE3 b\u1ECF qua h\u1ED3 s\u01A1 gi\u1ECDng v\u0103n. B\u1EA3n nh\xE1p d\xF9ng gi\u1ECDng kh\u1EDFi \u0111\u1EA7u trung t\xEDnh.",
    "ob.conv.recap.corpus": "Kho v\u0103n b\u1EA3n c\u1EE7a b\u1EA1n \u0111\xE3 c\xF3 {words} t\u1EEB do ch\xEDnh b\u1EA1n vi\u1EBFt.",
    "ob.conv.recap.readTerminal": "Ch\xE0o b\u1EA1n quay l\u1EA1i. T\xF4i \u0111\xE3 \u0111\u1ECDc xong {host}: {count} ph\xE1t hi\u1EC7n k\xE8m ngu\u1ED3n, \u1EDF b\xEAn d\u01B0\u1EDBi.",
    "ob.conv.recap.readReading": "Ch\xE0o b\u1EA1n quay l\u1EA1i. T\xF4i v\u1EABn \u0111ang \u0111\u1ECDc {host}. S\u1ED1 trang \u0111\u1EBFn gi\u1EDD: {pages}.",
    "ob.conv.recap.readFailed": "Ch\xE0o b\u1EA1n quay l\u1EA1i. L\u01B0\u1EE3t \u0111\u1ECDc {host} tr\u01B0\u1EDBc \u0111\xF3 ch\u01B0a xong. H\xE3y \u0111\u01B0a t\xF4i m\u1ED9t website l\u1EA7n n\u1EEFa, ho\u1EB7c k\u1EC3 tr\u1EF1c ti\u1EBFp cho t\xF4i.",
    "ob.conv.recap.readDeferred": "Ch\xE0o b\u1EA1n quay l\u1EA1i. L\u01B0\u1EE3t \u0111\u1ECDc {host} c\u1EE7a t\xF4i \u0111ang t\u1EA1m d\u1EEBng. H\xE3y \u0111\u01B0a t\xF4i m\u1ED9t website l\u1EA7n n\u1EEFa, ho\u1EB7c k\u1EC3 tr\u1EF1c ti\u1EBFp cho t\xF4i.",
    "ob.conv.connect.pick": "H\xE3y ch\u1ECDn m\u1ED9t nh\xE0 cung c\u1EA5p \u0111\u1EC3 xem ch\xEDnh x\xE1c vi\u1EC7c k\u1EBFt n\u1ED1i l\xE0m g\xEC, ho\u1EB7c b\u1ECF qua v\xE0 k\u1EBFt n\u1ED1i sau trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.connect.skip": "T\u1EA1m b\u1ECF qua vi\u1EC7c k\u1EBFt n\u1ED1i",
    "ob.conv.linkedin.cardBody": "Bi\u1EBFn m\u1EA1ng l\u01B0\u1EDBi quan h\u1EC7 c\u1EE7a b\u1EA1n th\xE0nh t\xE0i kho\u1EA3n v\xE0 contact, v\xE0 b\xE1o khi m\u1ED9t ng\u01B0\u1EDDi quen \u0111\u1ED5i vi\u1EC7c.",
    "ob.conv.linkedin.limitsToggle": "Margince th\u1EA5y \u0111\u01B0\u1EE3c g\xEC v\xE0 kh\xF4ng th\u1EA5y g\xEC",
    "ob.conv.linkedin.scope1Lead": "Danh s\xE1ch k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n \u2014",
    "ob.conv.linkedin.scope1Rest": "t\xEAn, ch\u1EE9c danh, c\xF4ng ty v\xE0 ng\xE0y b\u1EA1n k\u1EBFt n\u1ED1i.",
    "ob.conv.linkedin.scope2Lead": "Kh\xF4ng g\xEC kh\xE1c.",
    "ob.conv.linkedin.scope2Rest": "Kh\xF4ng tin nh\u1EAFn, kh\xF4ng b\xE0i \u0111\u0103ng, kh\xF4ng ai-\u0111\xE3-xem-b\u1EA1n, kh\xF4ng ho\u1EA1t \u0111\u1ED9ng.",
    "ob.conv.linkedin.scope3Lead": "M\u1EA1ng l\u01B0\u1EDBi quan h\u1EC7 v\u1EABn l\xE0 c\u1EE7a b\u1EA1n.",
    "ob.conv.linkedin.scope3Rest": "\u0110\u01B0\u1EE3c ghi nh\u1EADn cho b\u1EA1n, kh\xF4ng bao gi\u1EDD cho c\xF4ng ty, v\xE0 ng\u1EAFt k\u1EBFt n\u1ED1i l\xE0 g\u1EE1 \u0111i.",
    "ob.conv.linkedin.scope4Lead": "Kh\xF4ng ai b\u1ECB li\xEAn h\u1EC7.",
    "ob.conv.linkedin.scope4Rest": "Vi\u1EC7c k\u1EBFt n\u1ED1i kh\xF4ng g\u1EEDi l\u1EDDi m\u1EDDi hay tin nh\u1EAFn n\xE0o, kh\xF4ng bao gi\u1EDD.",
    "ob.conv.linkedin.neverContacts": "K\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n kh\xF4ng th\xE0nh contact. Ch\xFAng ch\u1EC9 tr\u1EA3 l\u1EDDi: ai \u1EDF \u0111\xE2y \u0111\xE3 quen h\u1ECD?",
    "ob.conv.linkedin.profileLabel": "\u0110\u01B0\u1EDDng d\u1EABn h\u1ED3 s\u01A1 LinkedIn c\u1EE7a b\u1EA1n",
    "ob.conv.linkedin.profilePlaceholder": "https://www.linkedin.com/in/\u2026",
    "ob.conv.linkedin.profileWhy": "\u0110\u1EC3 m\u1EA1ng l\u01B0\u1EDBi ghi \u0111\xEDch danh b\u1EA1n: \u201CAnna quen h\u1ECD\u201D, kh\xF4ng ph\u1EA3i \u201Cc\xF4ng ty quen h\u1ECD\u201D.",
    "ob.conv.linkedin.authorize": "C\u1EA5p quy\u1EC1n qua LinkedIn",
    "ob.conv.linkedin.appPending": "\u1EE8ng d\u1EE5ng LinkedIn c\xF2n ch\u1EDD duy\u1EC7t n\xEAn ch\u01B0a \u0111\u1ED3ng b\u1ED9 g\xEC. H\xE3y t\u1EA3i Connections.csv l\xEAn trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.linkedin.skip": "T\u1EA1m b\u1ECF qua LinkedIn",
    "ob.conv.linkedin.connected": "\u0110\xE3 c\u1EA5p quy\u1EC1n LinkedIn. C\xE1c k\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n s\u1EBD \u0111\u1ED3ng b\u1ED9 ngay khi \u1EE9ng d\u1EE5ng \u0111\u01B0\u1EE3c duy\u1EC7t.",
    "ob.conv.linkedin.skipped": "\u0110\xE3 b\u1ECF qua LinkedIn. B\u1EA1n k\u1EBFt n\u1ED1i l\xFAc n\xE0o c\u0169ng \u0111\u01B0\u1EE3c trong C\xE0i \u0111\u1EB7t.",
    "ob.conv.connect.artifactTitle": "K\u1EBFt n\u1ED1i h\u1ED9p th\u01B0",
    "ob.conv.connect.artifactEmpty": "H\xE3y ch\u1ECDn m\u1ED9t nh\xE0 cung c\u1EA5p trong cu\u1ED9c tr\xF2 chuy\u1EC7n v\xE0 khung k\u1EBFt n\u1ED1i t\u01B0\u01A1ng \u1EE9ng s\u1EBD m\u1EDF \u1EDF \u0111\xE2y.",
    "ob.conv.next.decisionOne": "1 quy\u1EBFt \u0111\u1ECBnh \u0111ang ch\u1EDD",
    "ob.conv.next.build": "S\u1EB5n s\xE0ng d\u1EF1ng gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    // The setup rail: five stops, one word each. Long enough to name the step,
    // short enough that five of them fit a column at 10px.
    "ob.rail.read": "\u0110\u1ECDc",
    "ob.rail.confirm": "X\xE1c nh\u1EADn",
    "ob.rail.voice": "Gi\u1ECDng v\u0103n",
    "ob.rail.ready": "S\u1EB5n s\xE0ng",
    "ob.rail.connect": "K\u1EBFt n\u1ED1i",
    // --- the gate: the first screen after sign-in -------------------------
    // One question and nothing else. Nobody should meet the whole tool on their
    // first screen, so the gate names what it will do, what it costs the reader
    // (two minutes), and who decides (they do) — then asks once.
    "ob.gate.title": "Ch\xE0o {name}, t\xF4i l\xE0 AI c\u1EE7a Margince.",
    "ob.gate.titleAnonymous": "T\xF4i l\xE0 AI c\u1EE7a Margince.",
    "ob.gate.sub": "T\xF4i \u0111\u1ECDc website c\u1EE7a b\u1EA1n v\xE0 so\u1EA1n h\u1ED3 s\u01A1 c\xF4ng ty. B\u1EA1n duy\u1EC7t tr\u01B0\u1EDBc khi l\u01B0u. Kho\u1EA3ng hai ph\xFAt.",
    "ob.gate.trustToggle": "C\xE1ch ho\u1EA1t \u0111\u1ED9ng",
    "ob.gate.trustBody": "T\xF4i ch\u1EC9 \u0111\u1ECDc trang c\xF4ng khai. Kh\xF4ng g\xEC \u0111\u01B0\u1EE3c l\u01B0u cho \u0111\u1EBFn khi b\u1EA1n x\xE1c nh\u1EADn, v\xE0 kh\xF4ng g\xEC \u0111\u01B0\u1EE3c g\u1EEDi \u0111i n\u1EBFu b\u1EA1n ch\u01B0a duy\u1EC7t.",
    "ob.gate.field": "\u0110\u1ECBa ch\u1EC9 website c\u1EE7a b\u1EA1n",
    "ob.gate.placeholder": "congtycuaban.com",
    "ob.gate.submit": "\u0110\u1ECDc website c\u1EE7a t\xF4i",
    "ob.gate.altPrompt": "Kh\xF4ng c\xF3 s\u1EB5n website?",
    "ob.gate.altAction": "T\u1EF1 nh\u1EADp th\xF4ng tin",
    "ob.gate.invalidUrl": "C\xE1i n\xE0y kh\xF4ng gi\u1ED1ng m\u1ED9t \u0111\u1ECBa ch\u1EC9 web. H\xE3y th\u1EED d\u1EA1ng congtycuaban.com.",
    // One string for two failures that look identical to the reader: the request
    // to start never landed, or the read started and did not finish. {detail} is
    // the server's own guidance and may be empty, so the sentence has to stand
    // without it.
    "ob.gate.startFailed": "T\xF4i kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c website \u0111\xF3. {detail} H\xE3y th\u1EED \u0111\u1ECBa ch\u1EC9 kh\xE1c, ho\u1EB7c t\u1EF1 nh\u1EADp th\xF4ng tin.",
    // A deferred read is shelved, not broken: the server will come back to it. So
    // this says what is true and names both doors, without asking the reader to
    // fix anything.
    "ob.gate.readPaused": "L\u01B0\u1EE3t \u0111\u1ECDc \u0111ang t\u1EA1m d\u1EEBng. {detail} N\xF3 s\u1EBD t\u1EF1 ch\u1EA1y ti\u1EBFp, ho\u1EB7c b\u1EA1n \u0111\u01B0a t\xF4i \u0111\u1ECBa ch\u1EC9 kh\xE1c.",
    // --- the read theatre -------------------------------------------------
    // Volume made visible. The wire gives no page-count denominator, so every
    // number here is an open count — never "14 of 18", never a bar with a known
    // end, because inventing the total would be inventing data.
    "ob.scan.title": "\u0110ang \u0111\u1ECDc {host}",
    "ob.scan.sub": "M\u1ED7i d\u1EEF ki\u1EC7n \u0111\u1EC1u gi\u1EEF trang xu\u1EA5t x\u1EE9, b\u1EA1n ki\u1EC3m tra \u0111\u01B0\u1EE3c m\u1ECDi \u0111i\u1EC1u t\xF4i n\xF3i.",
    "ob.scan.doneTitle": "\u0110\xE3 \u0111\u1ECDc {host}",
    "ob.scan.doneSub": "{facts} d\u1EEF ki\u1EC7n v\xE0 {fields} tr\u01B0\u1EDDng h\u1ED3 s\u01A1, m\u1ED7i m\u1EE5c k\xE8m trang xu\u1EA5t x\u1EE9. \u0110ang m\u1EDF ph\u1EA7n r\xE0 so\xE1t.",
    "ob.scan.phaseCrawling": "\u0110ang t\u1EA3i c\xE1c trang",
    "ob.scan.phaseExtracting": "\u0110ang t\xECm ra b\u1EA1n b\xE1n g\xEC",
    "ob.scan.phaseQueued": "\u0110ang x\u1EBFp h\xE0ng, s\u1EAFp b\u1EAFt \u0111\u1EA7u",
    "ob.scan.phaseDeferred": "\u0110ang t\u1EA1m d\u1EEBng",
    "ob.scan.pagesRead": "\u0111\xE3 \u0111\u1ECDc {pages} trang",
    "ob.scan.pagesSkipped": "b\u1ECF qua {count}",
    "ob.scan.factsSoFar": "{count} d\u1EEF ki\u1EC7n \u0111\u1EBFn gi\u1EDD",
    "ob.scan.stillReading": "v\u1EABn \u0111ang \u0111\u1ECDc",
    "ob.scan.pageStripLabel": "C\xE1c trang \u0111\xE3 \u0111\u1ECDc \u0111\u1EBFn gi\u1EDD",
    "ob.scan.logLabel": "C\xE1c trang t\xF4i \u0111ang \u0111i qua, m\u1EDBi nh\u1EA5t tr\u01B0\u1EDBc",
    "ob.scan.pageFetched": "{url} \u2014 \u0111\xE3 \u0111\u1ECDc",
    "ob.scan.pageSkipped": "{url} \u2014 \u0111\xE3 b\u1ECF qua: {reason}",
    "ob.scan.pageFailed": "{url} \u2014 kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c: {reason}",
    "ob.scan.pageNoReason": "kh\xF4ng ghi nh\u1EADn l\xFD do",
    "ob.scan.pageStatusFetched": "\u0111\xE3 \u0111\u1ECDc",
    "ob.scan.pageStatusSkipped": "\u0111\xE3 b\u1ECF qua: {reason}",
    "ob.scan.pageStatusFailed": "kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c: {reason}",
    "ob.scan.skipReason.robots": "trang n\xE0y y\xEAu c\u1EA7u t\xF4i kh\xF4ng \u0111\u1ECDc n\xF3",
    "ob.scan.skipReason.offDomain": "n\xF3 n\u1EB1m \u1EDF m\u1ED9t t\xEAn mi\u1EC1n kh\xE1c",
    "ob.scan.skipReason.pageCap": "t\xF4i \u0111\xE3 \u0111\u1ECDc \u0111\u1EE7 s\u1ED1 trang m\xE0 m\u1ED9t l\u01B0\u1EE3t \u0111\u1ECDc cho ph\xE9p",
    "ob.scan.skipReason.byteCap": "l\u01B0\u1EE3t \u0111\u1ECDc n\xE0y \u0111\xE3 nh\u1EADn \u0111\u1EE7 l\u01B0\u1EE3ng v\u0103n b\u1EA3n cho ph\xE9p",
    "ob.scan.skipReason.unreadable": "t\xF4i kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c trang n\xE0y",
    "ob.scan.transparency": "Minh b\u1EA1ch",
    "ob.scan.costLine": "{calls} l\u01B0\u1EE3t g\u1ECDi \xB7 {tokens} token \xB7 {cost}",
    "ob.scan.costPending": "ch\u01B0a t\xEDnh ph\xED l\u01B0\u1EE3t g\u1ECDi m\xF4 h\xECnh n\xE0o",
    "ob.scan.costUnpriced": " \xB7 c\xF3 ph\u1EA7n d\xF9ng ch\u01B0a c\xF3 gi\xE1",
    // --- the live panel: the sourced record building itself ----------------
    "ob.live.headReading": "\u0110ang \u0111\u1ECDc {host}",
    "ob.live.headDone": "\u0110\xE3 \u0111\u1ECDc {host}",
    "ob.live.nothingSaved": "Ch\u01B0a c\xF3 g\xEC \u0111\u01B0\u1EE3c l\u01B0u. Xong vi\u1EC7c t\xF4i s\u1EBD cho b\u1EA1n xem t\u1EA5t c\u1EA3.",
    "ob.live.summaryHeading": "\u0110\xE2y l\xE0 nh\u1EEFng g\xEC t\xF4i hi\u1EC3u \u0111\u01B0\u1EE3c",
    "ob.live.summaryYouAre": "B\u1EA1n l\xE0",
    "ob.live.summaryYouSell": "B\u1EA1n b\xE1n",
    "ob.live.summaryYouSellTo": "B\u1EA1n b\xE1n cho",
    "ob.live.summaryVolume": "{facts} d\u1EEF ki\u1EC7n t\u1EEB {pages} trang, \u0111\xE3 \u0111i\u1EC1n s\u1EB5n. M\u1EDF m\u1EE5c b\u1EA5t k\u1EF3 \u0111\u1EC3 ki\u1EC3m tra.",
    "ob.live.stepWebsite": "T\u1EEB l\u1EA7n \u0111\u1ECDc website c\u1EE7a b\u1EA1n",
    "ob.live.stepVoice": "Gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    "ob.live.stepConnect": "H\u1ED9p th\u01B0 v\xE0 l\u1ECBch",
    "ob.live.stateDone": "xong",
    "ob.live.stateNow": "\u0111ang ch\u1EA1y",
    "ob.live.stateWaiting": "\u0111ang ch\u1EDD",
    "ob.live.review": "R\xE0 so\xE1t",
    "ob.live.hide": "\u1EA8n \u0111i",
    "ob.live.countFields": "{count} tr\u01B0\u1EDDng",
    "ob.live.countFacts": "{count} d\u1EEF ki\u1EC7n",
    "ob.live.countPeople": "{count} \u0111\u1EC1 xu\u1EA5t lead",
    "ob.live.countPages": "\u0111\u1ECDc {read} \xB7 b\u1ECF qua {skipped}",
    "ob.live.cardIdentity": "Danh t\xEDnh c\xF4ng ty",
    "ob.live.cardPositioning": "\u0110\u1ECBnh v\u1ECB v\xE0 g\xF3c b\xE1n h\xE0ng",
    "ob.live.cardPeople": "Ng\u01B0\u1EDDi t\xECm \u0111\u01B0\u1EE3c",
    "ob.live.cardCoverage": "T\xF4i \u0111\xE3 \u0111\u1ECDc g\xEC v\xE0 b\u1ECF qua g\xEC",
    "ob.live.cardVoice": "H\u1ED3 s\u01A1 gi\u1ECDng v\u0103n",
    "ob.live.cardConnect": "\u0110\xE3 k\u1EBFt n\u1ED1i",
    "ob.live.voiceNotBuilt": "ch\u01B0a d\u1EF1ng",
    "ob.live.connectNone": "ch\u01B0a k\u1EBFt n\u1ED1i g\xEC",
    "ob.live.noValue": "\u2014",
    "ob.live.peopleEmpty": "Ch\u01B0a c\xF3 ai. T\xF4i ch\u1EC9 \u0111\u1EC1 xu\u1EA5t m\u1ED9t ng\u01B0\u1EDDi khi trang web n\xEAu c\u1EA3 t\xEAn l\u1EABn vai tr\xF2.",
    "ob.live.coverageWarning": "C\u1EA3nh b\xE1o",
    "ob.live.coverageStopped": "D\u1EEBng s\u1EDBm",
    "ob.live.stoppedPageCap": "T\xF4i \u0111\xE3 ch\u1EA1m gi\u1EDBi h\u1EA1n s\u1ED1 trang cho m\u1ED9t l\u01B0\u1EE3t \u0111\u1ECDc, n\xEAn v\u1EABn c\xF2n ph\u1EA7n website c\u1EE7a b\u1EA1n m\xE0 t\xF4i ch\u01B0a m\u1EDF.",
    "ob.live.stoppedByteCap": "T\xF4i \u0111\xE3 ch\u1EA1m gi\u1EDBi h\u1EA1n dung l\u01B0\u1EE3ng cho m\u1ED9t l\u01B0\u1EE3t \u0111\u1ECDc, n\xEAn v\u1EABn c\xF2n ph\u1EA7n website c\u1EE7a b\u1EA1n m\xE0 t\xF4i ch\u01B0a m\u1EDF.",
    "ob.live.stoppedBudget": "T\xF4i \u0111\xE3 ch\u1EA1m h\u1EA1n m\u1EE9c cho m\u1ED9t l\u01B0\u1EE3t \u0111\u1ECDc, n\xEAn v\u1EABn c\xF2n ph\u1EA7n website c\u1EE7a b\u1EA1n m\xE0 t\xF4i ch\u01B0a m\u1EDF.",
    "ob.live.stoppedDeadline": "T\xF4i \u0111\xE3 h\u1EBFt th\u1EDDi gian cho m\u1ED9t l\u01B0\u1EE3t \u0111\u1ECDc, n\xEAn v\u1EABn c\xF2n ph\u1EA7n website c\u1EE7a b\u1EA1n m\xE0 t\xF4i ch\u01B0a m\u1EDF.",
    "ob.live.coverageSkipped": "\u0110\xE3 b\u1ECF qua",
    "ob.live.coverageFailed": "Kh\xF4ng \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "ob.live.coverageClean": "M\u1ECDi trang t\xF4i th\u1EED \u0111\u1EC1u t\u1EA3i v\u1EC1 \u0111\u01B0\u1EE3c. Kh\xF4ng trang n\xE0o b\u1ECB b\u1ECF qua hay l\u1ED7i.",
    // --- facts: preview card and the full table ----------------------------
    "ob.facts.title": "D\u1EEF ki\u1EC7n",
    "ob.facts.catCompany": "C\xF4ng ty",
    "ob.facts.catOffering": "S\u1EA3n ph\u1EA9m d\u1ECBch v\u1EE5",
    "ob.facts.catMarket": "Th\u1ECB tr\u01B0\u1EDDng",
    "ob.facts.catSignal": "T\xEDn hi\u1EC7u",
    "ob.facts.catAll": "T\u1EA5t c\u1EA3",
    "ob.facts.mixLabel": "D\u1EEF ki\u1EC7n theo nh\xF3m",
    "ob.facts.selected": "S\u1EBD l\u01B0u {selected} / {total}",
    "ob.facts.selectAll": "Ch\u1ECDn t\u1EA5t c\u1EA3",
    "ob.facts.clearAll": "B\u1ECF ch\u1ECDn t\u1EA5t c\u1EA3",
    "ob.facts.previewNote": "\u0110ang hi\u1EC7n {count} d\u1EEF ki\u1EC7n c\xF3 \u0111\u1ED9 tin c\u1EADy cao nh\u1EA5t.",
    "ob.facts.openTable": "M\u1EDF b\u1EA3ng \u0111\u1EA7y \u0111\u1EE7",
    "ob.facts.tableTitle": "T\u1EA5t c\u1EA3 d\u1EEF ki\u1EC7n t\xF4i \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "ob.facts.search": "T\xECm trong d\u1EEF ki\u1EC7n",
    "ob.facts.hits": "{hits} / {total}",
    "ob.facts.colSave": "L\u01B0u",
    "ob.facts.colCategory": "Nh\xF3m",
    "ob.facts.colFact": "D\u1EEF ki\u1EC7n",
    "ob.facts.colSource": "Ngu\u1ED3n",
    "ob.facts.colConfidence": "\u0110\u1ED9 tin c\u1EADy",
    "ob.facts.rowSave": "L\u01B0u d\u1EEF ki\u1EC7n: {fact}",
    "ob.facts.noMatch": "Kh\xF4ng c\xF3 g\xEC kh\u1EDBp t\xECm ki\u1EBFm \u0111\xF3.",
    // The card only mounts once the read has settled, so its empty state reports a
    // finished search that found nothing — not one still in progress.
    "ob.facts.empty": "T\xF4i \u0111\xE3 \u0111\u1ECDc website nh\u01B0ng kh\xF4ng r\xFAt ra \u0111\u01B0\u1EE3c d\u1EEF ki\u1EC7n ri\xEAng n\xE0o. Nh\u1EEFng g\xEC t\xF4i hi\u1EC3u \u0111\u01B0\u1EE3c n\u1EB1m \u1EDF c\xE1c m\u1EE5c ph\xEDa tr\xEAn, m\u1ED7i m\u1EE5c k\xE8m ngu\u1ED3n.",
    "ob.facts.close": "Xong",
    "ob.facts.closeTable": "\u0110\xF3ng b\u1EA3ng",
    "ob.facts.capReached": "B\u1EA1n l\u01B0u \u0111\u01B0\u1EE3c t\u1ED1i \u0111a {max} d\u1EEF ki\u1EC7n. H\xE3y b\u1ECF ch\u1ECDn m\u1ED9t m\u1EE5c \u0111\u1EC3 c\xF3 ch\u1ED7 cho m\u1EE5c kh\xE1c.",
    // --- the payoff: what two minutes actually bought ----------------------
    // Counts, not congratulation. Every cell is a real number off the wire, and
    // a cell with no number says so rather than showing a zero that looks earned.
    // Two leads for one moment. The first is only true when the install really was
    // empty minutes ago; a setup picked up across days is the supported path, and
    // the payoff above all else may not overstate.
    "ob.payoff.lead": "V\xE0i ph\xFAt tr\u01B0\u1EDBc \u0111\xE2y c\xF2n l\xE0 m\u1ED9t b\u1EA3n c\xE0i \u0111\u1EB7t tr\u1ED1ng.",
    "ob.payoff.leadResumed": "Kh\u1EDFi \u0111\u1EA7u \u0111\xE2y l\xE0 m\u1ED9t b\u1EA3n c\xE0i \u0111\u1EB7t tr\u1ED1ng.",
    "ob.payoff.factsRead": "d\u1EEF ki\u1EC7n \u0111\xE3 \u0111\u1ECDc",
    "ob.payoff.factsConfirmed": "d\u1EEF ki\u1EC7n b\u1EA1n \u0111\xE3 x\xE1c nh\u1EADn",
    "ob.payoff.peopleFound": "ng\u01B0\u1EDDi t\xECm \u0111\u01B0\u1EE3c",
    "ob.payoff.profileFields": "tr\u01B0\u1EDDng h\u1ED3 s\u01A1",
    "ob.payoff.voiceWords": "t\u1EEB trong gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n",
    "ob.payoff.pagesRead": "trang \u0111\xE3 \u0111\u1ECDc",
    "ob.payoff.voiceNotTrained": "ch\u01B0a hu\u1EA5n luy\u1EC7n gi\u1ECDng v\u0103n",
    "ob.payoff.body": "M\u1ECDi th\u1EE9 trong \u0111\xF3 b\u1EA1n \u0111\u1EC1u s\u1EEDa \u0111\u01B0\u1EE3c, v\xE0 m\u1ED7i gi\xE1 tr\u1ECB v\u1EABn tr\u1ECF v\u1EC1 trang xu\u1EA5t x\u1EE9.",
    "ob.payoff.defaults": "T\xF4i ch\u1EDD b\u1EA1n x\xE1c nh\u1EADn v\xE0 kh\xF4ng ghi \u0111\xE8 tr\u01B0\u1EDDng b\u1EA1n nh\u1EADp. \u0110\u1ED5i c\u1EA3 hai trong C\xE0i \u0111\u1EB7t \u2192 B\u1EADc t\u1EF1 ch\u1EE7.",
    "ob.payoff.seats": "Vi\u1EC7c c\xF2n l\u1EA1i l\xE0 c\xE1c \u0111\u1ED3ng nghi\u1EC7p c\u1EE7a b\u1EA1n. M\u1ED7i su\u1EA5t ng\u01B0\u1EDDi d\xF9ng \u0111\u1EC1u t\xEDnh ph\xED, n\xEAn b\u1EA1n t\u1EA1o h\u1ECD trong C\xE0i \u0111\u1EB7t \u2192 Ng\u01B0\u1EDDi d\xF9ng.",
    "ob.payoff.understood": "\u0110\xE3 r\xF5",
    // --- the handoff into the app -----------------------------------------
    "ob.enter.cta": "V\xE0o Margince",
    "ob.enter.assembling": "\u0110ang d\u1EF1ng t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n",
    // --- the mailbox backread ---------------------------------------------
    // A separate operation from connecting, and the copy has to keep them
    // separate: connecting grants access, the backread spends budget reading
    // history. Read-only, and it writes nothing until the reader approves.
    "ob.backread.heading": "T\xF4i n\xEAn \u0111\u1ECDc ng\u01B0\u1EE3c l\u1EA1i bao xa?",
    "ob.backread.window3m": "3 th\xE1ng \u2014 b\u1ED1i c\u1EA3nh g\u1EA7n \u0111\xE2y",
    "ob.backread.window6m": "6 th\xE1ng \u2014 n\xEAn ch\u1ECDn",
    "ob.backread.window12m": "12 th\xE1ng \u2014 tr\u1ECDn m\u1ED9t chu k\u1EF3 b\xE1n h\xE0ng",
    "ob.backread.estimate": "Kho\u1EA3ng {messages} th\u01B0 trong kho\u1EA3ng th\u1EDDi gian \u0111\xF3.",
    "ob.backread.estimateHeuristic": "\u01AF\u1EDBc t\xEDnh t\u1EEB h\u1ED9p th\u01B0, ch\u01B0a \u0111\u1EBFm th\u1EADt.",
    "ob.backread.estimateCost": "Kho\u1EA3ng {cost} ti\u1EC1n g\u1ECDi m\xF4 h\xECnh.",
    "ob.backread.estimateFailed": "T\xF4i kh\xF4ng \u01B0\u1EDBc t\xEDnh \u0111\u01B0\u1EE3c kho\u1EA3ng th\u1EDDi gian \u0111\xF3: {detail} B\u1EA1n v\u1EABn b\u1EAFt \u0111\u1EA7u \u0111\u01B0\u1EE3c, ho\u1EB7c ch\u1ECDn kho\u1EA3ng kh\xE1c.",
    "ob.backread.note": "L\u01B0\u1EE3t \u0111\u1ECDc l\u1ECBch s\u1EED ch\u1EC9 \u0111\u1ECDc. B\u1EA1n xem m\u1ECDi ng\u01B0\u1EDDi v\xE0 c\xF4ng ty t\xF4i t\xECm \u0111\u01B0\u1EE3c tr\u01B0\u1EDBc khi ghi.",
    "ob.backread.start": "K\u1EBFt n\u1ED1i v\xE0 \u0111\u1ECDc",
    "ob.backread.startFailed": "T\xF4i kh\xF4ng b\u1EAFt \u0111\u1EA7u \u0111\u01B0\u1EE3c l\u01B0\u1EE3t \u0111\u1ECDc l\u1ECBch s\u1EED: {detail} H\xE3y th\u1EED l\u1EA1i, ho\u1EB7c \u0111i ti\u1EBFp r\u1ED3i b\u1EAFt \u0111\u1EA7u sau trong C\xE0i \u0111\u1EB7t.",
    "ob.backread.running": "\u0110ang \u0111\u1ECDc h\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n",
    "ob.backread.runningNote": "B\u1EA1n c\u1EE9 \u0111\u1EC3 ch\u1EA1y v\xE0 l\xE0m vi\u1EC7c ti\u1EBFp. T\xF4i s\u1EBD \u0111\u1ECDc ti\u1EBFp t\u1EEB ch\u1ED7 \u0111ang d\u1EDF.",
    "ob.backread.queued": "\u0110\xE3 x\u1EBFp h\xE0ng. S\u1EBD b\u1EAFt \u0111\u1EA7u trong gi\xE2y l\xE1t.",
    "ob.backread.progress": "{scanned} / kho\u1EA3ng {total} th\u01B0",
    "ob.backread.progressNoTotal": "{scanned} th\u01B0 \u0111\u1EBFn gi\u1EDD",
    "ob.backread.tallyMessages": "th\u01B0 \u0111\xE3 \u0111\u1ECDc",
    "ob.backread.tallyCaptured": "\u0111\xE3 gi\u1EEF l\u1EA1i",
    "ob.backread.tallySkipped": "\u0111\xE3 b\u1ECF qua",
    "ob.backread.tallyPeople": "ng\u01B0\u1EDDi t\xECm \u0111\u01B0\u1EE3c",
    "ob.backread.tallyCompanies": "c\xF4ng ty t\xECm \u0111\u01B0\u1EE3c",
    "ob.backread.doneHeading": "\u0110\xE2y l\xE0 nh\u1EEFng g\xEC c\xF3 trong \u0111\xF3.",
    "ob.backread.doneNote": "Ch\u01B0a c\xF3 g\xEC \u0111\u01B0\u1EE3c ghi. M\u1ECDi th\u1EE9 t\xF4i t\xECm \u0111\u01B0\u1EE3c \u0111ang ch\u1EDD b\u1EA1n r\xE0 so\xE1t trong h\u1ED9p ph\xEA duy\u1EC7t.",
    "ob.backread.failed": "L\u01B0\u1EE3t \u0111\u1ECDc l\u1ECBch s\u1EED \u0111\xE3 d\u1EEBng: {detail} K\u1EBFt n\u1ED1i c\u1EE7a b\u1EA1n v\u1EABn \u1ED5n \u2014 b\u1EA1n b\u1EAFt \u0111\u1EA7u l\u1EA1i \u0111\u01B0\u1EE3c trong C\xE0i \u0111\u1EB7t.",
    "ob.backread.cancelled": "T\xF4i \u0111\xE3 d\u1EEBng \u0111\u1ECDc. Kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c ghi.",
    "ob.backread.cancelledPartial": "T\xF4i \u0111\xE3 d\u1EEBng \u0111\u1ECDc. Nh\u1EEFng g\xEC \u0111\xE3 thu th\u1EADp v\u1EABn \u0111\u01B0\u1EE3c gi\u1EEF \u2014 \u0111ang ch\u1EDD b\u1EA1n trong h\u1ED9p ph\xEA duy\u1EC7t.",
    "ob.backread.cancelFailed": "T\xF4i kh\xF4ng d\u1EEBng \u0111\u01B0\u1EE3c l\u01B0\u1EE3t \u0111\u1ECDc: {detail} H\xE3y th\u1EED l\u1EA1i \u2014 trong l\xFAc \u0111\xF3 l\u01B0\u1EE3t \u0111\u1ECDc v\u1EABn ch\u1EA1y.",
    "ob.backread.detailUnavailable": "\u0110\xE3 c\xF3 l\u1ED7i ngo\xE0i d\u1EF1 ki\u1EBFn.",
    "ob.backread.cancel": "D\u1EEBng \u0111\u1ECDc",
    "ob.backread.explore": "Trong l\xFAc ch\u1EDD, kh\xE1m ph\xE1 Margince",
    "ob.backread.skip": "Ch\u01B0a \u0111\u1ECDc l\u1ECBch s\u1EED l\xFAc n\xE0y",
    "auth.title": "Margince",
    "auth.checking": "\u0110ang ki\u1EC3m tra phi\xEAn c\u1EE7a b\u1EA1n\u2026",
    "auth.pageTitle": "\u0110\u0103ng nh\u1EADp \xB7 Margince",
    "auth.loginTitle": "\u0110\u0103ng nh\u1EADp Margince",
    // Short declaratives rather than one comma-joined sentence (VOICE-RULE-1):
    // each clause is a separate fact about the installation, and a reader who
    // stops after the first has still read a true sentence. Two of them, not
    // three — "Margince runs on your own server" is a claim about the product,
    // and someone at a login screen is here to get in. What is left is the
    // provisioning fact (A97, invite-only): what to do when there is no sign-up
    // link.
    "auth.loginSub": "T\xE0i kho\u1EA3n do qu\u1EA3n tr\u1ECB vi\xEAn c\u1EE7a b\u1EA1n c\u1EA5p. Kh\xF4ng c\xF3 \u0111\u0103ng k\xFD t\u1EF1 do.",
    "auth.coreDisclosure": "Margince \xB7 h\u1EC7 th\u1ED1ng AI",
    "auth.coreBoundary": "T\xF4i ch\u1EC9 d\xF9ng \u0111\u01B0\u1EE3c ng\u1EEF c\u1EA3nh c\u1EE7a b\u1EA1n sau khi Margince x\xE1c minh \u0111\xFAng l\xE0 b\u1EA1n.",
    // The scope of the context the statement above is about. Bounded on purpose:
    // "nothing else" is what keeps it a limit rather than a list of capabilities,
    // which is what the artifact's version of this line was.
    "auth.coreScope": "Ng\u1EEF c\u1EA3nh \u0111\xF3 l\xE0 th\u01B0 c\u1EE7a b\u1EA1n, l\u1ECBch c\u1EE7a b\u1EA1n, v\xE0 nh\u1EEFng g\xEC t\xF4i \u0111\u1ECDc \u0111\u01B0\u1EE3c tr\xEAn web m\u1EDF. Kh\xF4ng g\xEC kh\xE1c, v\xE0 kh\xF4ng g\xEC khi ch\u01B0a \u0111\u01B0\u1EE3c b\u1EA1n cho ph\xE9p.",
    "auth.corePermission": "T\xF4i d\xF9ng \u0111\xFAng quy\u1EC1n c\u1EE7a b\u1EA1n.",
    "auth.coreCites": "T\xF4i d\u1EABn ngu\u1ED3n nh\u1EEFng g\xEC t\xECm \u0111\u01B0\u1EE3c.",
    "auth.coreWaits": "T\xF4i ch\u1EDD tr\u01B0\u1EDBc khi th\u1EF1c hi\u1EC7n h\xE0nh \u0111\u1ED9ng ra b\xEAn ngo\xE0i.",
    // The fourth limit. The mockup's five became four, and one that did not
    // travel says why: "enriches records from sources it names" is a capability
    // claim, and ADR-0076 Decision 2 admits only limits. This one is a limit.
    "auth.coreMarks": "T\xF4i \u0111\xE1nh d\u1EA5u m\u1ECDi gi\xE1 tr\u1ECB do t\xF4i ghi.",
    "auth.coreConfigured": "\u0110\xE3 c\u1EA5u h\xECnh",
    "auth.coreUnconfigured": "AI ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5u h\xECnh",
    "auth.coreStillWorks": "CRM v\u1EABn ho\u1EA1t \u0111\u1ED9ng.",
    "auth.coreDevelopment": "AI ch\u1EBF \u0111\u1ED9 ph\xE1t tri\u1EC3n",
    "auth.coreModeCloud": "\u0111\u1ECBnh tuy\u1EBFn qua cloud",
    "auth.coreModeLocal": "\u0111\u1ECBnh tuy\u1EBFn c\u1EE5c b\u1ED9",
    "auth.coreModeHybrid": "\u0111\u1ECBnh tuy\u1EBFn k\u1EBFt h\u1EE3p",
    "auth.coreModeNone": "kh\xF4ng \u0111\u1ECBnh tuy\u1EBFn m\xF4 h\xECnh",
    "auth.coreModeDevelopment": "\u0111\u01B0\u1EDDng ph\xE1t tri\u1EC3n ngo\u1EA1i tuy\u1EBFn",
    "auth.coreProviderAnthropic": "Anthropic",
    "auth.coreProviderGemini": "Gemini",
    "auth.coreProviderOllama": "Ollama",
    "auth.coreProviderOpenAI": "OpenAI",
    "auth.coreProviderCompatible": "nh\xE0 cung c\u1EA5p t\u01B0\u01A1ng th\xEDch",
    "auth.coreProviderVllm": "vLLM",
    // The shortest label that still names the field (VOICE-RULE-1), pinned by the
    // login spec §7.1/§7.2 (Amendment 4) and reconciling
    // single-organization-auth-concept.md §12, which already drew "Email".
    "auth.email": "Email",
    // A placeholder is an EXAMPLE, never an instruction and never the label
    // again. "Enter your email" in a placeholder is a label that disappears.
    // The address is the login spec §7.2's, and the reserved example domain
    // rather than a plausible one: `company.com` belongs to somebody.
    "auth.emailPlaceholder": "name@example.com",
    "auth.password": "M\u1EADt kh\u1EA9u",
    "auth.passwordPlaceholder": "M\u1EADt kh\u1EA9u",
    "auth.passwordHint": "\xEDt nh\u1EA5t 12 k\xFD t\u1EF1",
    "auth.showPassword": "Hi\u1EC7n m\u1EADt kh\u1EA9u",
    "auth.hidePassword": "\u1EA8n m\u1EADt kh\u1EA9u",
    "auth.capsLock": "Caps Lock \u0111ang b\u1EADt",
    // NOT the label of a served provider button. A real installation's button text
    // is `oidc_providers[].label` off the wire, server-owned, and the client never
    // composes it. This is what the ui-preview fixture uses to stand in for that
    // server in the reader's own language — see app/ui-preview.ts.
    "auth.continueWith": "Ti\u1EBFp t\u1EE5c v\u1EDBi {brand}",
    // Labels the password path, not the provider buttons above it: where the
    // installation runs SSO, the form beneath this divider is the fallback door.
    "auth.orDivider": "ho\u1EB7c",
    // §7.1 verbatim. The noun is "organization", not "workspace": ADR-0061/A107
    // keeps `workspace` internal and §7.3 removed it from authentication. And the
    // line states that ACCESS is restricted, never that data is safe, encrypted or
    // compliant — VOICE-RULE-7 rules those out here, because they are outcome
    // claims the installation's own configuration can contradict, on the screen a
    // CISO reads on the way in.
    "auth.legalProtected": "Quy\u1EC1n truy c\u1EADp t\u1ED5 ch\u1EE9c n\xE0y b\u1ECB gi\u1EDBi h\u1EA1n.",
    "auth.legalTerms": "\u0110i\u1EC1u kho\u1EA3n",
    "auth.legalPrivacy": "Quy\u1EC1n ri\xEAng t\u01B0",
    "auth.signIn": "\u0110\u0103ng nh\u1EADp",
    "auth.signingIn": "\u0110ang \u0111\u0103ng nh\u1EADp\u2026",
    "auth.failed": "Kh\xF4ng th\xE0nh c\xF4ng",
    "auth.errCredentials": "Kh\xF4ng th\u1EC3 \u0111\u0103ng nh\u1EADp. H\xE3y ki\u1EC3m tra email v\xE0 m\u1EADt kh\u1EA9u r\u1ED3i th\u1EED l\u1EA1i.",
    "auth.errRateLimited": "Qu\xE1 nhi\u1EC1u l\u1EA7n th\u1EED \u0111\u0103ng nh\u1EADp. H\xE3y \u0111\u1EE3i m\u1ED9t l\xE1t r\u1ED3i th\u1EED l\u1EA1i.",
    "auth.errUnreachable": "Kh\xF4ng k\u1EBFt n\u1ED1i \u0111\u01B0\u1EE3c t\u1EDBi Margince. H\xE3y ki\u1EC3m tra k\u1EBFt n\u1ED1i r\u1ED3i th\u1EED l\u1EA1i.",
    "auth.retry": "Th\u1EED l\u1EA1i",
    "auth.noticeSignedOut": "B\u1EA1n \u0111\xE3 \u0111\u0103ng xu\u1EA5t.",
    "auth.noticeSessionExpired": "Phi\xEAn c\u1EE7a b\u1EA1n \u0111\xE3 h\u1EBFt h\u1EA1n. H\xE3y \u0111\u0103ng nh\u1EADp l\u1EA1i \u0111\u1EC3 ti\u1EBFp t\u1EE5c.",
    "auth.connectionTitle": "Kh\xF4ng k\u1EBFt n\u1ED1i \u0111\u01B0\u1EE3c t\u1EDBi Margince",
    "auth.connectionBody": "H\xE3y ki\u1EC3m tra k\u1EBFt n\u1ED1i r\u1ED3i th\u1EED l\u1EA1i. N\u1EBFu v\u1EABn v\u1EADy, c\xF3 th\u1EC3 m\xE1y ch\u1EE7 \u0111ang kh\u1EDFi \u0111\u1ED9ng l\u1EA1i.",
    "auth.unavailableTitle": "B\u1EA3n c\xE0i \u0111\u1EB7t ch\u01B0a s\u1EB5n s\xE0ng",
    "auth.unavailableBody": "B\u1EA3n c\xE0i \u0111\u1EB7t Margince n\xE0y ch\u01B0a s\u1EB5n s\xE0ng \u0111\u1EC3 b\u1EA1n \u0111\u0103ng nh\u1EADp. C\u1EA7n ng\u01B0\u1EDDi v\u1EADn h\xE0nh ho\xE0n t\u1EA5t ho\u1EB7c s\u1EEDa l\u1EA1i ph\u1EA7n thi\u1EBFt l\u1EADp.",
    "auth.forgotLink": "Qu\xEAn m\u1EADt kh\u1EA9u?",
    "auth.forgotTitle": "\u0110\u1EB7t l\u1EA1i m\u1EADt kh\u1EA9u",
    // Two sentences, sentence-cased, with no dash. VOICE-RULE-5 forbids an em or
    // en dash anywhere in user-facing copy, and a lowercase opening mid-surface
    // reads as a fragment rather than as a sentence. Same for auth.resetSub.
    "auth.forgotSub": "Nh\u1EADp email c\u1EE7a b\u1EA1n. N\u1EBFu \u0111\u1ECBa ch\u1EC9 \u0111\xF3 c\xF3 t\xE0i kho\u1EA3n, li\xEAn k\u1EBFt \u0111\u1EB7t l\u1EA1i \u0111ang tr\xEAn \u0111\u01B0\u1EDDng t\u1EDBi.",
    "auth.sendResetLink": "G\u1EEDi li\xEAn k\u1EBFt \u0111\u1EB7t l\u1EA1i",
    "auth.forgotSentTitle": "H\xE3y ki\u1EC3m tra h\u1ED9p th\u01B0",
    "auth.forgotSentBody": "N\u1EBFu \u0111\u1ECBa ch\u1EC9 \u0111\xF3 c\xF3 t\xE0i kho\u1EA3n, li\xEAn k\u1EBFt \u0111\u1EB7t l\u1EA1i \u0111ang tr\xEAn \u0111\u01B0\u1EDDng t\u1EDBi. Li\xEAn k\u1EBFt h\u1EBFt h\u1EA1n sau m\u1ED9t gi\u1EDD.",
    "auth.resetTitle": "Ch\u1ECDn m\u1EADt kh\u1EA9u m\u1EDBi",
    "auth.resetSub": "Li\xEAn k\u1EBFt c\u1EE7a b\u1EA1n c\xF2n hi\u1EC7u l\u1EF1c. H\xE3y ch\u1ECDn m\u1EADt kh\u1EA9u m\u1EDBi.",
    "auth.newPassword": "M\u1EADt kh\u1EA9u m\u1EDBi",
    "auth.setNewPassword": "\u0110\u1EB7t m\u1EADt kh\u1EA9u m\u1EDBi",
    "auth.resetFailed": "Li\xEAn k\u1EBFt \u0111\u1EB7t l\u1EA1i \u0111\xF3 kh\xF4ng h\u1EE3p l\u1EC7, \u0111\xE3 d\xF9ng, ho\u1EB7c \u0111\xE3 h\u1EBFt h\u1EA1n.",
    // The password was refused, not the link — so the link is still good and the
    // user must not be sent to replace it.
    "auth.resetRejectedPassword": "M\u1EADt kh\u1EA9u \u0111\xF3 b\u1ECB t\u1EEB ch\u1ED1i. H\xE3y ch\u1ECDn m\u1EADt kh\u1EA9u kh\xE1c r\u1ED3i th\u1EED l\u1EA1i.",
    // Neither the link's fault nor the user's: the token is untouched, so retrying
    // the same one is the right advice. Two sentences, no dash (VOICE-RULE-5).
    "auth.resetServerFailed": "Hi\u1EC7n ch\u01B0a \u0111\u1EB7t \u0111\u01B0\u1EE3c m\u1EADt kh\u1EA9u cho b\u1EA1n. Li\xEAn k\u1EBFt v\u1EABn c\xF2n hi\u1EC7u l\u1EF1c, n\xEAn h\xE3y th\u1EED l\u1EA1i sau gi\xE2y l\xE1t.",
    // Its own key rather than auth.errRateLimited, which says "sign-in attempts":
    // this user is setting a password, not signing in, and copy that names the
    // wrong action reads as the wrong error.
    "auth.resetRateLimited": "Qu\xE1 nhi\u1EC1u l\u1EA7n th\u1EED. H\xE3y \u0111\u1EE3i m\u1ED9t l\xE1t r\u1ED3i \u0111\u1EB7t l\u1EA1i m\u1EADt kh\u1EA9u.",
    "auth.requestNewLink": "Y\xEAu c\u1EA7u li\xEAn k\u1EBFt m\u1EDBi",
    "auth.askAdminForNewLink": "H\xE3y h\u1ECFi qu\u1EA3n tr\u1ECB vi\xEAn c\u1EE7a b\u1EA1n \u0111\u1EC3 l\u1EA5y li\xEAn k\u1EBFt \u0111\u1EB7t m\u1EADt kh\u1EA9u m\u1EDBi.",
    "auth.resetDoneTitle": "\u0110\xE3 c\u1EADp nh\u1EADt m\u1EADt kh\u1EA9u",
    "auth.resetDoneBody": "M\u1EADt kh\u1EA9u c\u1EE7a b\u1EA1n \u0111\xE3 \u0111\u1ED5i v\xE0 m\u1ECDi phi\xEAn kh\xE1c \u0111\u1EC1u \u0111\xE3 \u0111\u0103ng xu\u1EA5t. H\xE3y \u0111\u0103ng nh\u1EADp b\u1EB1ng m\u1EADt kh\u1EA9u m\u1EDBi.",
    "auth.backToLogin": "Quay l\u1EA1i \u0111\u0103ng nh\u1EADp",
    "auth.signOut": "\u0110\u0103ng xu\u1EA5t",
    "client.back": "Quay l\u1EA1i Margince",
    "client.title": "Margince ngay c\u1EA1nh h\u1ED9p th\u01B0 c\u1EE7a b\u1EA1n",
    "client.sub": "b\u1EC1 m\u1EB7t ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng \u2014 kh\xF4ng khung \u1EE9ng d\u1EE5ng, bi\u1EBFt b\u1EA3n ghi \u0111ang xem",
    "client.sender": "Ng\u01B0\u1EDDi g\u1EEDi",
    "client.lookup": "Tra c\u1EE9u",
    "client.open360": "M\u1EDF m\xE0n h\xECnh 360",
    "client.unknown": "Ch\u01B0a c\xF3 trong t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n.",
    "client.unknownDetail": "Ng\u01B0\u1EDDi g\u1EEDi n\xE0y kh\xF4ng kh\u1EDBp contact n\xE0o b\u1EA1n xem \u0111\u01B0\u1EE3c. Kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c l\u1EA5y t\u1EEB n\u01A1i kh\xE1c.",
    "client.createLead": "Ghi nh\u1EADn th\xE0nh lead",
    "client.isolation": "ch\u1EC9 n\xF3i chuy\u1EC7n v\u1EDBi t\u1ED5 ch\u1EE9c C\u1EE6A B\u1EA0N",
    "client.attribution": "M\u1ECDi l\u01B0\u1EE3t ghi nh\u1EADn \u0111\u1EC1u \u0111\u01B0\u1EE3c quy tr\xE1ch v\xE0 ki\u1EC3m to\xE1n \u0111\u01B0\u1EE3c.",
    "book.title": "\u0110\u1EB7t l\u1ECBch h\u1ECDp",
    "book.sub": "l\u1ECBch tr\u1ED1ng l\u1EA5y tr\u1EF1c ti\u1EBFp t\u1EEB l\u1ECBch \u0111\xE3 k\u1EBFt n\u1ED1i",
    "book.min15": "15 ph\xFAt",
    "book.min30": "30 ph\xFAt",
    "book.min60": "60 ph\xFAt",
    "book.attendee": "Email ng\u01B0\u1EDDi tham d\u1EF1",
    "book.welcomeBack": "\u0110\xE3 nh\u1EADn ra: {name}",
    "book.subject": "Cu\u1ED9c h\u1ECDp qua Margince",
    "book.confirmed": "\u0110\xE3 \u0111\u1EB7t l\u1ECBch. Th\u01B0 m\u1EDDi \u0111ang tr\xEAn \u0111\u01B0\u1EDDng t\u1EDBi.",
    "book.failed": "Vi\u1EC7c \u0111\u1EB7t l\u1ECBch kh\xF4ng th\xE0nh \u2014 kh\xF4ng c\xF3 g\xEC \u0111\u01B0\u1EE3c l\xEAn l\u1ECBch.",
    "book.publicSub": "ch\u1ECDn m\u1ED9t khung gi\u1EDD \u2014 kh\xF4ng c\u1EA7n t\xE0i kho\u1EA3n",
    "book.name": "T\xEAn c\u1EE7a b\u1EA1n",
    "book.email": "Email c\u1EE7a b\u1EA1n",
    "book.consentWording": "T\xF4i \u0111\u1ED3ng \xFD cho l\u01B0u t\xEAn v\xE0 email c\u1EE7a t\xF4i \u0111\u1EC3 s\u1EAFp x\u1EBFp v\xE0 theo d\xF5i cu\u1ED9c h\u1ECDp n\xE0y.",
    "prefs.title": "Ch\u1ECDn nh\u1EEFng g\xEC b\u1EA1n nh\u1EADn t\u1EEB ch\xFAng t\xF4i",
    "prefs.sub": "M\u1ED7i m\u1EE5c \u0111\xEDch l\xE0 ri\xEAng bi\u1EC7t \u2014 kh\xF4ng ph\u1EA3i chuy\u1EC7n \u0111\u01B0\u1EE3c t\u1EA5t c\u1EA3 ho\u1EB7c kh\xF4ng g\xEC c\u1EA3. Th\u01B0 giao d\u1ECBch kh\xF4ng t\u1EAFt \u0111\u01B0\u1EE3c \u1EDF \u0111\xE2y, v\xEC b\u1EA1n c\u1EA7n ch\xFAng; m\u1ECDi th\u1EE9 c\xF2n l\u1EA1i l\xE0 quy\u1EC1n c\u1EE7a b\u1EA1n.",
    "prefs.invalidLink": "Li\xEAn k\u1EBFt n\xE0y kh\xF4ng c\xF2n hi\u1EC7u l\u1EF1c. Li\xEAn k\u1EBFt tu\u1EF3 ch\u1ECDn s\u1EBD h\u1EBFt h\u1EA1n v\xE0 c\xF3 th\u1EC3 b\u1ECB thu h\u1ED3i \u2014 h\xE3y l\u1EA5y m\u1ED9t li\xEAn k\u1EBFt m\u1EDBi t\u1EEB b\u1EA5t k\u1EF3 email g\u1EA7n \u0111\xE2y n\xE0o.",
    "prefs.rateLimited": "V\u1EEBa c\xF3 qu\xE1 nhi\u1EC1u l\u1EA7n th\u1EED t\u1EEB \u0111\xE2y. H\xE3y \u0111\u1EE3i m\u1ED9t ph\xFAt r\u1ED3i t\u1EA3i l\u1EA1i.",
    "prefs.subscribed": "\u0110\xE3 \u0111\u0103ng k\xFD",
    "prefs.notSubscribed": "Ch\u01B0a \u0111\u0103ng k\xFD \u2014 b\u1EA1n kh\xF4ng nh\u1EADn g\xEC cho m\u1EE5c \u0111\xEDch n\xE0y",
    "prefs.alwaysOn": "lu\xF4n b\u1EADt",
    "prefs.lockedWhy": "Th\u01B0 giao d\u1ECBch \u2014 kh\xF4ng thu\u1ED9c di\u1EC7n t\u1EEB ch\u1ED1i nh\u1EADn.",
    "prefs.notSaved": "Ch\u01B0a l\u01B0u.",
    "prefs.savePending": "\u0110ang ch\u1EDD: {changes}.",
    "prefs.saveProof": "Ch\xFAng t\xF4i ghi l\u1EA1i \u0111\xFAng n\u1ED9i dung b\u1EA1n \u0111\xE3 \u0111\u1ECDc k\xE8m d\u1EA5u th\u1EDDi gian l\xE0m b\u1EB1ng ch\u1EE9ng \u2014 r\u1ED3i n\xF3 \xE1p d\u1EE5ng cho m\u1ECDi l\u1EA7n g\u1EEDi v\u1EC1 sau.",
    "prefs.save": "L\u01B0u tu\u1EF3 ch\u1ECDn",
    "prefs.discard": "B\u1ECF thay \u0111\u1ED5i",
    "prefs.partialSave": "C\xF3 g\xEC \u0111\xF3 h\u1ECFng gi\u1EEFa ch\u1EEBng. M\u1ED9t ph\u1EA7n l\u1EF1a ch\u1ECDn c\u1EE7a b\u1EA1n c\xF3 th\u1EC3 \u0111\xE3 \u0111\u01B0\u1EE3c l\u01B0u \u2014 ch\xFAng t\xF4i \u0111\xE3 t\u1EA3i l\u1EA1i thi\u1EBFt l\u1EADp hi\u1EC7n t\u1EA1i \u0111\u1EC3 b\u1EA1n th\u1EA5y \u0111\xFAng m\xECnh \u0111ang \u1EDF \u0111\xE2u.",
    "prefs.wordingGeneric": '"H\xE3y g\u1EEDi cho t\xF4i {label}."',
    "prefs.wording.marketing_email": '"H\xE3y g\u1EEDi cho t\xF4i tin c\u1EADp nh\u1EADt s\u1EA3n ph\u1EA9m & email ti\u1EBFp th\u1ECB th\u1EC9nh tho\u1EA3ng."',
    "prefs.wording.events": '"H\xE3y g\u1EEDi cho t\xF4i l\u1EDDi m\u1EDDi s\u1EF1 ki\u1EC7n & webinar."',
    "prefs.unsubscribeAll": "Hu\u1EF7 \u0111\u0103ng k\xFD m\u1ECDi th\u01B0 ti\u1EBFp th\u1ECB",
    "prefs.unsubscribeAllHint": "Mu\u1ED1n d\u1EEBng to\xE0n b\u1ED9 th\u01B0 kh\xF4ng thi\u1EBFt y\u1EBFu c\xF9ng l\xFAc? B\u1EA1n v\u1EABn nh\u1EADn \u0111\u01B0\u1EE3c th\u01B0 giao d\u1ECBch.",
    "prefs.oneClickDone": "Xong \u2014 b\u1EA1n \u0111\xE3 ra kh\u1ECFi danh s\xE1ch email ti\u1EBFp th\u1ECB. Vi\u1EC7c n\xE0y c\xF3 hi\u1EC7u l\u1EF1c ngay tr\xEAn m\u1ECDi chi\u1EBFn d\u1ECBch.",
    "prefs.oneClickAlreadyOff": "Kh\xF4ng c\u1EA7n l\xE0m g\xEC \u2014 nh\u1EEFng m\u1EE5c n\xE0y v\u1ED1n \u0111\xE3 t\u1EAFt.",
    "prefs.undo": "Ho\xE0n t\xE1c \u2014 v\u1EABn nh\u1EADn th\u01B0 ti\u1EBFp th\u1ECB",
    "prefs.undoExplicit": "\u0110\u0103ng k\xFD l\u1EA1i l\xE0 m\u1ED9t s\u1EF1 \u0111\u1ED3ng \xFD r\xF5 r\xE0ng \u2014 ch\xFAng t\xF4i kh\xF4ng \xE2m th\u1EA7m b\u1EADt l\u1EA1i. H\xE3y l\u01B0u b\xEAn d\u01B0\u1EDBi \u0111\u1EC3 ghi nh\u1EADn s\u1EF1 ch\u1EA5p thu\u1EADn c\u1EE7a b\u1EA1n, ho\u1EB7c b\u1ECF thay \u0111\u1ED5i.",
    "auto.sub": "m\u1ED9t danh m\u1EE5c \u0111\xF3ng \u2014 ch\u1ECDn m\u1ED9t lo\u1EA1i, \u0111\u1EB7t tham s\u1ED1, b\u1EADt l\xEAn",
    "auto.readOnly": "Ch\u1EBF \u0111\u1ED9 ch\u1EC9 \u0111\u1ECDc \u2014 b\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n thay \u0111\u1ED5i t\u1EF1 \u0111\u1ED9ng ho\xE1.",
    "auto.catalog": "Th\u01B0 vi\u1EC7n kh\u1EDFi \u0111\u1EA7u",
    "auto.catalogSub": "t\u1EADp h\u1EE3p \u0111\xF3ng c\xE1c lo\u1EA1i t\u1EF1 \u0111\u1ED9ng ho\xE1",
    "auto.instances": "T\u1EF1 \u0111\u1ED9ng ho\xE1 \u0111\xE3 c\u1EA5u h\xECnh",
    "auto.use": "D\xF9ng m\u1EABu n\xE0y",
    "auto.name": "T\xEAn",
    "auto.create": "T\u1EA1o",
    "auto.createdPaused": "\u0110\xE3 t\u1EA1o \u1EDF tr\u1EA1ng th\xE1i t\u1EA1m d\u1EEBng \u2014 ch\u01B0a g\xEC ch\u1EA1y cho \u0111\u1EBFn khi b\u1EA1n b\u1EADt l\xEAn.",
    "auto.enable": "B\u1EADt",
    "auto.pause": "T\u1EA1m d\u1EEBng",
    "auto.delete": "Xo\xE1",
    "auto.statusEnabled": "\u0111ang b\u1EADt",
    "auto.statusPaused": "\u0111ang t\u1EA1m d\u1EEBng",
    "auto.runs.open": "L\u01B0\u1EE3t ch\u1EA1y",
    "auto.runs.title": "L\u1ECBch s\u1EED ch\u1EA1y",
    "auto.runs.filterAll": "T\u1EA5t c\u1EA3",
    "auto.runs.filterFired": "\u0110\xE3 k\xEDch ho\u1EA1t",
    "auto.runs.filterFailed": "Th\u1EA5t b\u1EA1i",
    "auto.runs.filterBlocked": "B\u1ECB ch\u1EB7n",
    "auto.runs.filterSkipped": "\u0110\xE3 b\u1ECF qua",
    "auto.runs.filterQueued": "Ch\u1EDD ph\xEA duy\u1EC7t",
    "auto.runs.empty": "T\u1EF1 \u0111\u1ED9ng ho\xE1 n\xE0y ch\u01B0a k\xEDch ho\u1EA1t l\u1EA7n n\xE0o.",
    "auto.runs.emptyFiltered": "Kh\xF4ng c\xF3 l\u01B0\u1EE3t ch\u1EA1y n\xE0o v\u1EDBi k\u1EBFt qu\u1EA3 n\xE0y.",
    "auto.runs.needsApproval": "c\u1EA7n ph\xEA duy\u1EC7t",
    "auto.runs.why": "V\xEC sao",
    "auto.runs.target": "B\u1EA3n ghi \u0111\xEDch",
    "auto.runs.result": "K\u1EBFt qu\u1EA3",
    "auto.runs.reason": "L\xFD do",
    "auto.runs.outcomeFired": "\u0111\xE3 k\xEDch ho\u1EA1t",
    "auto.runs.outcomeFailed": "th\u1EA5t b\u1EA1i",
    "auto.runs.outcomeBlocked": "b\u1ECB ch\u1EB7n",
    "auto.runs.outcomeSkipped": "\u0111\xE3 b\u1ECF qua",
    "auto.runs.outcomeQueued": "\u0111\xE3 x\u1EBFp h\xE0ng",
    "auto.preview.open": "Xem th\u1EED",
    "auto.preview.title": "Ph\u1EA1m vi \u1EA3nh h\u01B0\u1EDFng khi ch\u1EA1y th\u1EED",
    "auto.preview.window": "Kho\u1EA3ng th\u1EDDi gian",
    "auto.preview.window7": "7 ng\xE0y",
    "auto.preview.window30": "30 ng\xE0y",
    "auto.preview.window90": "90 ng\xE0y",
    "auto.preview.matchesNow": "Kh\u1EDBp l\xFAc n\xE0y: {n}",
    "auto.preview.wouldFire": "S\u1EBD k\xEDch ho\u1EA1t: ~{n} / {days} ng\xE0y",
    "auto.preview.notComputable": "Kh\xF4ng \u01B0\u1EDBc t\xEDnh \u0111\u01B0\u1EE3c t\u1EEB d\u1EEF li\u1EC7u qu\xE1 kh\u1EE9",
    "auto.preview.hidden": "{n} b\u1ECB \u1EA9n \u2014 kh\xF4ng c\xF3 quy\u1EC1n xem",
    "auto.preview.explainer": "M\u1ED9t l\u01B0\u1EE3t ch\u1EA1y th\u1EED ch\u1EC9 \u0111\u1ECDc \u2014 kh\xF4ng b\u1EA3n ghi n\xE0o b\u1ECB thay \u0111\u1ED5i v\xE0 kh\xF4ng g\xEC \u0111\u01B0\u1EE3c g\u1EEDi \u0111i.",
    "strength.title": "\u0110\u1ED9 b\u1EC1n quan h\u1EC7",
    "strength.score": "\u0110i\u1EC3m {score}/100",
    "strength.bucket.dormant": "T\u1EA1m l\u1EAFng",
    "strength.bucket.weak": "Y\u1EBFu",
    "strength.bucket.warm": "Th\xE2n thi\u1EBFt",
    "strength.bucket.strong": "B\u1EC1n ch\u1EB7t",
    "strength.factor.recency": "\u0110\u1ED9 g\u1EA7n \u0111\xE2y",
    "strength.factor.frequency": "T\u1EA7n su\u1EA5t",
    "strength.factor.reciprocity": "M\u1EE9c qua l\u1EA1i",
    "strength.factor.direction": "Chi\u1EC1u trao \u0111\u1ED5i",
    "strength.lastInteraction": "T\u01B0\u01A1ng t\xE1c g\u1EA7n nh\u1EA5t: {when}",
    "strength.none": "Ch\u01B0a c\xF3 t\u01B0\u01A1ng t\xE1c n\xE0o",
    "strength.inout": "{in} v\xE0o \xB7 {out} ra (90 ng\xE0y)",
    "strength.computedFrom": "T\xEDnh t\u1EEB {count} ho\u1EA1t \u0111\u1ED9ng",
    // The relationship-graph cards (ADR-0078). The colleague bands are PO-F-3b's
    // own vocabulary and deliberately differ from the workspace-wide card's:
    // the two measure different things and must not read as comparable.
    "network.title": "Ai b\xEAn m\xECnh quen h\u1ECD",
    "network.empty": "Ch\u01B0a ai b\xEAn m\xECnh ghi nh\u1EADn li\xEAn h\u1EC7 v\u1EDBi ng\u01B0\u1EDDi n\xE0y.",
    "network.interactions": "{count} l\u01B0\u1EE3t t\u01B0\u01A1ng t\xE1c (90 ng\xE0y)",
    "network.neverSpoken": "Ch\u01B0a ghi nh\u1EADn li\xEAn h\u1EC7",
    "network.bucket.none": "Ch\u01B0a li\xEAn h\u1EC7",
    "network.bucket.weak": "Y\u1EBFu",
    "network.bucket.moderate": "V\u1EEBa",
    "network.bucket.strong": "M\u1EA1nh",
    "coverage.title": "\u0110\u1ED9 ph\u1EE7",
    "coverage.clear": "Kh\xF4ng c\xF3 g\xEC \u0111\xE1ng l\u01B0u \xFD \u2014 deal n\xE0y qua m\u1ECDi ki\u1EC3m tra \u0111\u1ED9 ph\u1EE7.",
    "coverage.daysSinceTouch": "{days} ng\xE0y",
    "coverage.risk.single_threaded_theirs": "Ch\u1EC9 m\u1ED9t \u0111\u1EA7u m\u1ED1i",
    "coverage.risk.single_threaded_ours": "Ch\u1EC9 m\u1ED9t \u0111\u1ED3ng nghi\u1EC7p ph\u1EE5 tr\xE1ch",
    "coverage.risk.coverage_gap": "Kh\xF4ng c\xF3 ng\u01B0\u1EDDi \u1EE7ng h\u1ED9 \u0111ang tham gia",
    "coverage.risk.champion_left": "Ng\u01B0\u1EDDi \u1EE7ng h\u1ED9 \u0111\xE3 r\u1EDDi \u0111i",
    "coverage.risk.stakeholder_left": "B\xEAn li\xEAn quan \u0111\xE3 r\u1EDDi \u0111i",
    "coverage.risk.going_cold": "\u0110ang ngu\u1ED9i d\u1EA7n",
    "cf.title": "Tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh",
    "cf.formSection": "Tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh",
    "cf.subtitle": "Th\xEAm m\u1ED9t tr\u01B0\u1EDDng c\xF3 ki\u1EC3u \u0111\u01A1n gi\u1EA3n v\xE0o \u0111\u1ED1i t\u01B0\u1EE3ng b\u1EA1n \u0111\xE3 c\xF3 \u2014 ngay l\xFAc ch\u1EA1y, kh\xF4ng c\u1EA7n l\u1EADp tr\xECnh vi\xEAn, kh\xF4ng c\u1EA7n tri\u1EC3n khai. \u0110\u1ED1i t\u01B0\u1EE3ng m\u1EDBi v\xE0 quan h\u1EC7 m\u1EDBi th\xEC v\u1EABn ph\u1EA3i qua m\xE3 ngu\u1ED3n.",
    "cf.object": "\u0110\u1ED1i t\u01B0\u1EE3ng",
    "cf.obj.deal": "Deal",
    "cf.obj.organization": "C\xF4ng ty",
    "cf.obj.person": "Contact",
    "cf.obj.lead": "Lead",
    "cf.onObject": "Tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh tr\xEAn {object}",
    "cf.coreExcluded": "Kh\xF4ng hi\u1EC7n c\xE1c tr\u01B0\u1EDDng l\xF5i \u2014 ch\xFAng kh\xF4ng s\u1EEDa \u0111\u01B0\u1EE3c \u1EDF \u0111\xE2y",
    "cf.col.field": "Tr\u01B0\u1EDDng",
    "cf.col.type": "Lo\u1EA1i",
    "cf.col.addedBy": "Ng\u01B0\u1EDDi th\xEAm",
    "cf.addedByYou": "B\u1EA1n",
    "cf.addedByAdmin": "Qu\u1EA3n tr\u1ECB vi\xEAn",
    "cf.empty.deal": "Ch\u01B0a c\xF3 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh n\xE0o tr\xEAn Deal. H\xE3y th\xEAm m\u1ED9t tr\u01B0\u1EDDng b\xEAn d\u01B0\u1EDBi n\u1EBFu b\u1EA1n theo d\xF5i th\u1EE9 m\xE0 b\u1EA3n g\u1ED1c ch\u01B0a c\xF3.",
    "cf.empty.organization": "Ch\u01B0a c\xF3 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh n\xE0o tr\xEAn C\xF4ng ty. H\xE3y th\xEAm m\u1ED9t tr\u01B0\u1EDDng b\xEAn d\u01B0\u1EDBi n\u1EBFu b\u1EA1n theo d\xF5i th\u1EE9 m\xE0 b\u1EA3n g\u1ED1c ch\u01B0a c\xF3.",
    "cf.empty.person": "Ch\u01B0a c\xF3 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh n\xE0o tr\xEAn Contact. C\xE1c tr\u01B0\u1EDDng l\xF5i \u0111\xE3 bao qu\xE1t b\u1EA3n ghi contact; h\xE3y th\xEAm m\u1ED9t tr\u01B0\u1EDDng b\xEAn d\u01B0\u1EDBi n\u1EBFu b\u1EA1n theo d\xF5i th\xEAm.",
    "cf.empty.lead": "Ch\u01B0a c\xF3 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh n\xE0o tr\xEAn Lead. Tr\u01B0\u1EDDng b\u1EA1n th\xEAm \u1EDF \u0111\xE2y c\u0169ng xu\u1EA5t hi\u1EC7n khi m\u1ED9t lead \u0111\u01B0\u1EE3c chuy\u1EC3n th\xE0nh contact.",
    "cf.type.text": "V\u0103n b\u1EA3n",
    "cf.type.number": "S\u1ED1",
    "cf.type.date": "Ng\xE0y",
    "cf.type.currency": "Ti\u1EC1n t\u1EC7",
    "cf.type.picklist": "Danh s\xE1ch ch\u1ECDn",
    "cf.type.boolean": "C\xF3 / Kh\xF4ng",
    "cf.builder.addTo": "Th\xEAm m\u1ED9t tr\u01B0\u1EDDng v\xE0o {object}",
    "cf.builder.noCode": "kh\xF4ng c\u1EA7n vi\u1EBFt m\xE3",
    "cf.builder.intro": "Tr\u01B0\u1EDDng m\u1EDBi l\xE0 m\u1ED9t c\u1ED9t th\u1EADt tr\xEAn b\u1EA3ng s\u1EB5n c\xF3 \u2014 l\u1ECDc \u0111\u01B0\u1EE3c, \u0111\u01B0a v\xE0o b\xE1o c\xE1o \u0111\u01B0\u1EE3c, xu\u1EA5t ra \u0111\u01B0\u1EE3c, v\xE0 c\xF3 trong API nh\u01B0 m\u1ECDi tr\u01B0\u1EDDng l\xF5i. \u0110\xF3 kh\xF4ng ph\u1EA3i m\u1ED9t \u0111\u1ED1i t\u01B0\u1EE3ng m\u1EDBi.",
    "cf.label": "Nh\xE3n",
    "cf.apiKey": "Kho\xE1 API",
    "cf.apiKeyHint": "T\u1EF1 suy ra, kh\xF4ng \u0111\u1ED5i \u0111\u01B0\u1EE3c khi \u0111\xE3 d\xF9ng th\u1EADt. C\xF3 ti\u1EC1n t\u1ED1 cf_ n\xEAn kh\xF4ng bao gi\u1EDD tr\xF9ng v\u1EDBi m\u1ED9t tr\u01B0\u1EDDng l\xF5i.",
    "cf.typeLabel": "Lo\u1EA1i",
    "cf.currencyCode": "M\xE3 ti\u1EC1n t\u1EC7",
    "cf.currencyHint": "M\xE3 ISO-4217 ba ch\u1EEF c\xE1i (v\xED d\u1EE5 EUR, USD). Ti\u1EC1n \u0111\u01B0\u1EE3c l\u01B0u t\u1EDBi \u0111\u01A1n v\u1ECB xu.",
    "cf.options": "L\u1EF1a ch\u1ECDn",
    "cf.addOption": "Th\xEAm l\u1EF1a ch\u1ECDn",
    "cf.removeOption": "G\u1EE1 l\u1EF1a ch\u1ECDn",
    "cf.optionPlaceholder": "Nh\xE3n l\u1EF1a ch\u1ECDn",
    "cf.lastOptionBlocked": "Danh s\xE1ch ch\u1ECDn c\u1EA7n \xEDt nh\u1EA5t m\u1ED9t l\u1EF1a ch\u1ECDn",
    "cf.gate.title": "Vi\u1EC7c th\xEAm m\u1ED9t tr\u01B0\u1EDDng c\xF3 ki\u1EC3m so\xE1t.",
    "cf.gate.body": "Khi b\u1EA1n x\xE1c nh\u1EADn, tr\u01B0\u1EDDng n\xE0y th\xE0nh m\u1ED9t c\u1ED9t th\u1EADt tr\xEAn m\u1ECDi {object} \u2014 tr\xEAn trang 360, trong t\xECm ki\u1EBFm v\xE0 b\u1ED9 l\u1ECDc, danh s\xE1ch, b\u1EA3n xu\u1EA5t v\xE0 API. L\u1EA7n th\xEAm \u0111\u01B0\u1EE3c ghi v\xE0o nh\u1EADt k\xFD ki\u1EC3m to\xE1n.",
    "cf.refuse.title": "C\xE1i \u0111\xF3 tr\xF4ng gi\u1ED1ng m\u1ED9t \u0111\u1ED1i t\u01B0\u1EE3ng hay quan h\u1EC7 m\u1EDBi, kh\xF4ng ph\u1EA3i m\u1ED9t tr\u01B0\u1EDDng.",
    "cf.refuse.body": "Tr\xECnh d\u1EF1ng n\xE0y ch\u1EC9 th\xEAm tr\u01B0\u1EDDng \u0111\u01A1n gi\u1EA3n v\xE0o b\u1EA3n ghi s\u1EB5n c\xF3. M\u1ED9t \u0111\u1ED1i t\u01B0\u1EE3ng m\u1EDBi, m\u1ED9t li\xEAn k\u1EBFt gi\u1EEFa c\xE1c \u0111\u1ED1i t\u01B0\u1EE3ng, hay m\u1ED9t s\u1ED1 t\u1ED5ng h\u1EE3p t\xEDnh to\xE1n \u0111\u1EC1u l\xE0 thay \u0111\u1ED5i c\u1EA5u tr\xFAc \u2014 thay \u0111\u1ED5i \u0111\xF3 ra m\u1EAFt trong m\u1ED9t phi\xEAn b\u1EA3n m\u1EDBi c\u1EE7a Margince sau khi \u0111\u01B0\u1EE3c r\xE0 so\xE1t, do con ng\u01B0\u1EDDi l\xE0m, ch\u1EE9 kh\xF4ng ph\u1EA3i s\u1EA3n ph\u1EA9m t\u1EF1 s\u1EEDa m\xE3 c\u1EE7a ch\xEDnh m\xECnh.",
    "cf.refuse.route": "H\xE3y \u0111\u01B0a vi\u1EC7c \u0111\xF3 qua con \u0111\u01B0\u1EDDng ph\xE1t tri\u1EC3n \u2014 k\u1EF9 s\u01B0 c\u1EE7a ch\xEDnh b\u1EA1n, m\u1ED9t \u0111\u1ED1i t\xE1c tri\u1EC3n khai, ho\u1EB7c d\u1ECBch v\u1EE5 c\u1EE7a Gradion.",
    "cf.confirm": "X\xE1c nh\u1EADn v\xE0 th\xEAm tr\u01B0\u1EDDng",
    "cf.reset": "\u0110\u1EB7t l\u1EA1i",
    "cf.writing": "\u0111ang ghi\u2026",
    "cf.added": '\u0110\xE3 th\xEAm tr\u01B0\u1EDDng "{label}" \u2014 d\xF9ng \u0111\u01B0\u1EE3c ngay tr\xEAn 360, b\u1ED9 l\u1ECDc, b\u1EA3n xu\u1EA5t v\xE0 API',
    "cf.edit": "S\u1EEDa nh\xE3n",
    "cf.archive": "L\u01B0u tr\u1EEF tr\u01B0\u1EDDng",
    "cf.archived": '\u0110\xE3 l\u01B0u tr\u1EEF "{label}" \u2014 \u1EA9n kh\u1ECFi b\u1EA3n ghi m\u1EDBi, v\u1EABn gi\u1EEF trong nh\u1EADt k\xFD ki\u1EC3m to\xE1n v\xE0 l\u1ECBch s\u1EED (\u0111\u1EA3o ng\u01B0\u1EE3c \u0111\u01B0\u1EE3c)',
    "cf.renamePrompt": "Nh\xE3n m\u1EDBi",
    "cf.renamed": '\u0110\xE3 \u0111\u1ED5i t\xEAn th\xE0nh "{label}"',
    "cf.audit.title": "Thay \u0111\u1ED5i tr\u01B0\u1EDDng g\u1EA7n \u0111\xE2y",
    "cf.audit.empty": "Ch\u01B0a c\xF3 thay \u0111\u1ED5i n\xE0o v\u1EC1 tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh.",
    "cf.audit.loading": "\u0110ang t\u1EA3i c\xE1c thay \u0111\u1ED5i g\u1EA7n \u0111\xE2y\u2026",
    "cf.audit.error": "Kh\xF4ng t\u1EA3i \u0111\u01B0\u1EE3c c\xE1c thay \u0111\u1ED5i g\u1EA7n \u0111\xE2y \u2014 h\xE3y th\u1EED l\u1EA1i sau ch\u1ED1c l\xE1t.",
    "cf.audit.footer": "M\u1ECDi l\u1EA7n th\xEAm / s\u1EEDa / l\u01B0u tr\u1EEF \u0111\u1EC1u \u0111\u01B0\u1EE3c ghi v\u0129nh vi\u1EC5n v\xE0o nh\u1EADt k\xFD ki\u1EC3m to\xE1n.",
    "cf.noPermission": "B\u1EA1n ch\u1EC9 c\xF3 quy\u1EC1n \u0111\u1ECDc v\u1EDBi tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh \u2014 tr\xECnh d\u1EF1ng c\xF9ng c\xE1c n\xFAt s\u1EEDa v\xE0 l\u01B0u tr\u1EEF \u0111\u1EC1u b\u1ECB v\xF4 hi\u1EC7u ho\xE1.",
    "cf.retired": "\u0110\xE3 ng\u1EEBng d\xF9ng",
    "cf.propagate.title": "Tr\u01B0\u1EDDng m\u1EDBi xu\u1EA5t hi\u1EC7n \u1EDF \u0111\xE2u",
    "cf.propagate.360": "Tr\xEAn trang 360 c\u1EE7a b\u1EA3n ghi",
    "cf.propagate.filters": "Trong t\xECm ki\u1EBFm v\xE0 b\u1ED9 l\u1ECDc",
    "cf.propagate.list": "Th\xE0nh m\u1ED9t c\u1ED9t trong danh s\xE1ch / b\xE1o c\xE1o",
    "cf.propagate.export": "Trong b\u1EA3n xu\u1EA5t CSV",
    "cf.propagate.api": "Tr\xEAn API REST / MCP c\xF4ng khai",
    "nav.customFields": "Tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh",
    "settings.customFields": "Tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh",
    "settings.customFieldsSub": "Th\xEAm m\u1ED9t tr\u01B0\u1EDDng c\xF3 ki\u1EC3u v\xE0o \u0111\u1ED1i t\u01B0\u1EE3ng l\xF5i \u2014 kh\xF4ng c\u1EA7n code, kh\xF4ng c\u1EA7n tri\u1EC3n khai.",
    "settings.openCustomFields": "M\u1EDF tr\u01B0\u1EDDng tu\u1EF3 ch\u1EC9nh",
    "settings.tab.account": "T\xE0i kho\u1EA3n",
    "settings.tab.company": "B\u1ED1i c\u1EA3nh c\xF4ng ty",
    "settings.tab.ai": "AI & t\u1EF1 ch\u1EE7",
    "settings.tab.data": "M\xF4 h\xECnh d\u1EEF li\u1EC7u",
    "settings.tab.catalog": "Danh m\u1EE5c",
    "settings.tab.rates": "T\u1EF7 gi\xE1 & chi ph\xED",
    "settings.tab.privacy": "Quy\u1EC1n ri\xEAng t\u01B0 & ch\u1EA5p thu\u1EADn",
    "settings.tab.audit": "Nh\u1EADt k\xFD ki\u1EC3m to\xE1n",
    "settings.tab.voice": "Voice DNA",
    "settings.tab.integrations": "T\xEDch h\u1EE3p",
    "settings.tab.overlay": "Overlay",
    "settings.group.you": "C\xE1 nh\xE2n",
    "settings.group.org": "T\u1ED5 ch\u1EE9c",
    "settings.rates.fxTitle": "T\u1EF7 gi\xE1",
    "settings.rates.fxIntro": "T\u1EF7 gi\xE1 quy \u0111\u1ED5i s\u1ED1 ti\u1EC1n ngo\u1EA1i t\u1EC7 v\u1EC1 ti\u1EC1n t\u1EC7 g\u1ED1c c\u1EE7a b\u1EA1n. T\u1EF7 gi\xE1 m\u1EDBi c\xF3 hi\u1EC7u l\u1EF1c t\u1EEB h\xF4m nay tr\u1EDF \u0111i; t\u1EF7 gi\xE1 qu\xE1 kh\u1EE9 kh\xF4ng bao gi\u1EDD b\u1ECB s\u1EEDa.",
    "settings.rates.fxAdd": "\u0110\u1EB7t t\u1EF7 gi\xE1",
    "settings.rates.fxEmpty": "Ch\u01B0a c\xF3 t\u1EF7 gi\xE1 n\xE0o.",
    "settings.rates.fxModalTitle": "\u0110\u1EB7t m\u1ED9t t\u1EF7 gi\xE1",
    "settings.rates.rateToBase": "T\u1EF7 gi\xE1 (v\u1EC1 ti\u1EC1n t\u1EC7 g\u1ED1c)",
    "settings.rates.modelTitle": "Chi ph\xED m\xF4 h\xECnh AI",
    "settings.rates.modelIntro": "Gi\xE1 theo t\u1EEBng m\xF4 h\xECnh, t\xEDnh b\u1EB1ng USD cho m\u1ED7i 1M token, d\xF9ng \u0111\u1EC3 \u01B0\u1EDBc l\u01B0\u1EE3ng chi ti\xEAu AI. Ch\u1EC9 \u0111\u1EC3 minh b\u1EA1ch \u2014 gi\xE1 kh\xF4ng bao gi\u1EDD l\xE0m \u0111\u1ED5i c\xE1ch \u0111\u1ECBnh tuy\u1EBFn m\xF4 h\xECnh.",
    "settings.rates.modelAdd": "Th\xEAm gi\xE1 m\xF4 h\xECnh",
    "settings.rates.modelEmpty": "Ch\u01B0a c\xF3 gi\xE1 m\xF4 h\xECnh n\xE0o.",
    "settings.rates.modelModalTitle": "\u0110\u1EB7t gi\xE1 m\u1ED9t m\xF4 h\xECnh",
    "settings.rates.setRate": "L\u01B0u",
    "settings.rates.refresh": "L\xE0m m\u1EDBi t\u1EEB ngu\u1ED3n",
    "settings.rates.refreshEnqueued": "\u0110\xE3 y\xEAu c\u1EA7u l\xE0m m\u1EDBi \u2014 m\u1ECDi thay \u0111\u1ED5i \u0111\u01B0\u1EE3c \u0111\u1EC1 xu\u1EA5t s\u1EBD hi\u1EC7n trong h\u1ED9p ph\xEA duy\u1EC7t.",
    "settings.rates.colFrom": "T\u1EEB",
    "settings.rates.colRate": "T\u1EF7 gi\xE1 (\u2192{base})",
    "settings.rates.colEffective": "Hi\u1EC7u l\u1EF1c t\u1EEB",
    "settings.rates.colProvider": "Nh\xE0 cung c\u1EA5p",
    "settings.rates.colModel": "M\xF4 h\xECnh",
    "settings.rates.colInput": "\u0110\u1EA7u v\xE0o $/M",
    "settings.rates.colOutput": "\u0110\u1EA7u ra $/M",
    "settings.rates.colCacheRead": "\u0110\u1ECDc cache $/M",
    "settings.rates.colCacheWrite": "Ghi cache $/M",
    "settings.voice.title": "Voice DNA",
    "settings.voice.intro": "Gi\u1ECDng v\u0103n ri\xEAng c\u1EE7a b\u1EA1n. N\xF3 \u0111\u1ECBnh h\xECnh c\xE1c b\u1EA3n nh\xE1p vi\u1EBFt cho b\u1EA1n, ch\u1EC9 ri\xEAng b\u1EA1n th\u1EA5y, v\xE0 ch\u1EC9 h\u1ECDc t\u1EEB nh\u1EEFng ngu\u1ED3n b\u1EA1n th\xEAm v\xE0o.",
    "settings.voice.emptyTitle": "Ch\u01B0a c\xF3 Voice DNA",
    "settings.voice.emptyBody": "H\xE3y th\xEAm v\xE0i m\u1EABu v\u0103n b\xEAn d\u01B0\u1EDBi r\u1ED3i d\u1EF1ng Voice DNA c\u1EE7a b\u1EA1n \u2014 ho\u1EB7c l\xE0m vi\u1EC7c \u0111\xF3 trong Onboarding.",
    "settings.voice.status.collecting": "\u0110ang thu th\u1EADp",
    "settings.voice.status.ready": "S\u1EB5n s\xE0ng",
    "settings.voice.status.stale": "C\u1EA7n d\u1EF1ng l\u1EA1i",
    "settings.voice.bandThin": "m\u1ECFng",
    "settings.voice.bandGood": "\u0111\u1EE7",
    "settings.voice.bandRich": "d\xE0y",
    "settings.voice.bandSharp": "s\u1EAFc",
    "settings.voice.version": "phi\xEAn b\u1EA3n {n}",
    "settings.voice.derivedLabel": "Gi\u1ECDng v\u0103n r\xFAt ra \u0111\u01B0\u1EE3c",
    "settings.voice.derivedEmpty": "Ch\u01B0a d\u1EF1ng \u2014 h\xE3y th\xEAm m\u1EABu v\u0103n r\u1ED3i d\u1EF1ng \u0111\u1EC3 xem gi\u1ECDng v\u0103n r\xFAt ra \u0111\u01B0\u1EE3c.",
    "settings.voice.personalityLabel": "Tu\u1EF3 ch\u1ECDn c\u1EE7a b\u1EA1n",
    "settings.voice.personalityPlaceholder": "Ghi ch\xFA v\u1EC1 gi\u1ECDng v\u0103n b\u1EA1n mu\u1ED1n \u2014 gi\u1EEF nguy\xEAn \u0111\xFAng nh\u01B0 b\u1EA1n vi\u1EBFt; m\xF4 h\xECnh kh\xF4ng bao gi\u1EDD ghi \u0111\xE8 ph\u1EA7n n\xE0y.",
    "settings.voice.savePreferences": "L\u01B0u tu\u1EF3 ch\u1ECDn",
    "settings.voice.corpusLabel": "M\u1EABu v\u0103n",
    "settings.voice.meter": "{count} tr\xEAn {target} t\u1EEB",
    "settings.voice.register.email": "email",
    "settings.voice.register.social": "m\u1EA1ng x\xE3 h\u1ED9i",
    "settings.voice.register.long_form": "v\u0103n d\xE0i",
    "settings.voice.register.spoken": "v\u0103n n\xF3i",
    "settings.voice.register.general": "chung",
    "settings.voice.bandDrop": "G\u1EE1 m\u1EE5c n\xE0y s\u1EBD h\u1EA1 gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n t\u1EEB {from} xu\u1ED1ng {to}. H\xE3y b\u1EA5m g\u1EE1 l\u1EA7n n\u1EEFa \u0111\u1EC3 x\xE1c nh\u1EADn.",
    "voice.insights.avoidLabel": "Gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n tr\xE1nh \u0111i\u1EC1u g\xEC",
    "voice.insights.voiceScore": "kh\u1EDBp gi\u1ECDng {pct}%",
    "voice.insights.next.addTranscript": "H\xE3y th\xEAm m\u1ED9t b\u1EA3n ghi cu\u1ED9c g\u1ECDi hay cu\u1ED9c h\u1ECDp \u2014 l\u1EDDi n\xF3i l\xE0 ngu\u1ED3n c\xF3 t\xEDn hi\u1EC7u m\u1EA1nh nh\u1EA5t c\u1EE7a b\u1EA1n.",
    "voice.insights.next.addEmail": "H\xE3y th\xEAm email \u0111\xE3 g\u1EEDi \u2014 \u0111\xF3 l\xE0 ngu\u1ED3n ch\xEDnh cho c\xE1ch b\u1EA1n vi\u1EBFt trong c\xF4ng vi\u1EC7c.",
    "voice.insights.next.addWords": "H\xE3y th\xEAm kho\u1EA3ng {count} t\u1EEB n\u1EEFa \u0111\u1EC3 \u0111\u1EA1t m\u1EE9c s\u1EAFc n\xE9t.",
    "voice.insights.next.atTarget": "Kho v\u0103n b\u1EA3n c\u1EE7a b\u1EA1n \u0111\xE3 \u0111\u1EA1t m\u1EE9c mong mu\u1ED1n; th\u1EC9nh tho\u1EA3ng th\xEAm b\xE0i vi\u1EBFt g\u1EA7n \u0111\xE2y \u0111\u1EC3 gi\u1EEF cho kho lu\xF4n t\u01B0\u01A1i m\u1EDBi.",
    "voice.status.active": "\u0111ang d\xF9ng",
    "voice.status.candidate": "ch\u1EDD r\xE0 so\xE1t",
    "voice.status.superseded": "\u0111\xE3 b\u1ECB thay",
    "voice.status.rejected": "\u0111\xE3 t\u1EEB ch\u1ED1i",
    "voice.classification.routine": "thay \u0111\u1ED5i th\u01B0\u1EDDng l\u1EC7",
    "voice.classification.material": "thay \u0111\u1ED5i \u0111\xE1ng k\u1EC3",
    "voice.outcome.autoActivated": "t\u1EF1 \u0111\u1ED9ng k\xEDch ho\u1EA1t",
    "voice.outcome.reviewRequired": "c\u1EA7n r\xE0 so\xE1t",
    "voice.outcome.manuallyActivated": "do b\u1EA1n k\xEDch ho\u1EA1t",
    "voice.outcome.rejected": "\u0111\xE3 t\u1EEB ch\u1ED1i",
    "voice.outcome.rollback": "\u0111\xE3 kh\xF4i ph\u1EE5c",
    "voice.history.versionRow": "v{n} \xB7",
    "voice.history.loadMore": "Hi\u1EC7n c\xE1c m\u1EE5c c\u0169 h\u01A1n",
    "voice.insights.provenance": "D\u1EF1ng t\u1EEB kho v\u0103n b\u1EA3n c\u1EE7a b\u1EA1n \xB7 v{n}",
    "voice.insights.statWords": "S\u1ED1 t\u1EEB: {count}",
    "voice.insights.statSources": "S\u1ED1 ngu\u1ED3n: {count}",
    "voice.insights.statSentence": "\u2248{count} t\u1EEB m\u1ED7i c\xE2u",
    "voice.insights.thinkingLabel": "C\xE1ch b\u1EA1n suy ngh\u0129",
    "voice.insights.movesLabel": "Nh\u1EEFng n\u01B0\u1EDBc \u0111i \u0111\u1EB7c tr\u01B0ng c\u1EE7a b\u1EA1n \u2014 b\u1EB1ng ch\xEDnh l\u1EDDi b\u1EA1n",
    "voice.insights.samplesLabel": "B\u1EA3n nh\xE1p m\u1EABu theo gi\u1ECDng c\u1EE7a b\u1EA1n",
    "voice.insights.draftOnly": "ch\u1EC9 l\xE0 b\u1EA3n nh\xE1p \u2014 ch\u01B0a t\u1EEBng g\u1EEDi",
    "voice.insights.disclosure": "B\u1EA3n nh\xE1p c\xF3 AI h\u1ED7 tr\u1EE3; m\u1ECDi l\u01B0\u1EE3t g\u1EEDi v\u1EABn l\xE0 quy\u1EBFt \u0111\u1ECBnh c\u1EE7a con ng\u01B0\u1EDDi.",
    "voice.insights.nextBestLabel": "\u0110\u1EC3 t\u1ED1t h\u01A1n n\u1EEFa:",
    "voice.candidate.title": "M\u1ED9t phi\xEAn b\u1EA3n gi\u1ECDng v\u0103n m\u1EDBi (v{n}) \u0111ang ch\u1EDD b\u1EA1n r\xE0 so\xE1t.",
    "voice.candidate.apply": "D\xF9ng phi\xEAn b\u1EA3n n\xE0y",
    "voice.candidate.reject": "Gi\u1EEF gi\u1ECDng v\u0103n hi\u1EC7n t\u1EA1i",
    "voice.history.label": "Phi\xEAn b\u1EA3n v\xE0 qu\xE1 tr\xECnh h\u1ECDc",
    "voice.history.empty": "Ch\u01B0a c\xF3 phi\xEAn b\u1EA3n n\xE0o \u2014 h\xE3y d\u1EF1ng gi\u1ECDng v\u0103n c\u1EE7a b\u1EA1n tr\u01B0\u1EDBc.",
    "voice.history.deltasLabel": "Nh\u1EEFng g\xEC \u0111\xE3 thay \u0111\u1ED5i",
    "voice.history.deltaRow": "v{from} \u2192 v{to}",
    "voice.history.learning": "H\u1ECDc li\xEAn t\u1EE5c \u2014 b\u1EA3n nh\xE1p \u0111\xE3 ph\u1EE5c v\u1EE5: {drafted} \xB7 \u0111\xE3 s\u1EEDa tr\u01B0\u1EDBc khi g\u1EEDi: {edited} \xB7 \u0111\xE3 t\u1EEB ch\u1ED1i: {rejected}.",
    "voice.history.rollback": "Kh\xF4i ph\u1EE5c phi\xEAn b\u1EA3n {n}",
    "settings.voice.corpusEmpty": "Ch\u01B0a c\xF3 m\u1EABu v\u0103n n\xE0o.",
    "settings.voice.excluded": "\u0111\xE3 lo\u1EA1i tr\u1EEB",
    "settings.voice.removeSource": "G\u1EE1 m\u1EABu v\u0103n",
    "settings.voice.pastedLabel": "V\u0103n b\u1EA3n \u0111\xE3 d\xE1n",
    "settings.voice.addPlaceholder": "D\xE1n m\u1ED9t email, b\xE0i \u0111\u0103ng, hay b\u1EA5t c\u1EE9 g\xEC b\u1EA1n \u0111\xE3 vi\u1EBFt\u2026",
    "settings.voice.addSource": "Th\xEAm m\u1EABu v\u0103n",
    "settings.voice.addFirstLabel": "M\u1EABu v\u0103n \u0111\u1EA7u ti\xEAn c\u1EE7a b\u1EA1n",
    "settings.voice.addFirstCta": "Th\xEAm v\xE0 b\u1EAFt \u0111\u1EA7u Voice DNA c\u1EE7a t\xF4i",
    "settings.voice.buildsTitle": "B\u1EA3n d\u1EF1ng",
    "settings.voice.building": "\u0110ang d\u1EF1ng\u2026",
    "settings.voice.rebuild": "D\u1EF1ng l\u1EA1i Voice DNA",
    "settings.voice.buildNeedsWords": "Th\xEAm kho\u1EA3ng {n} t\u1EEB n\u1EEFa l\xE0 t\xF4i d\u1EF1ng \u0111\u01B0\u1EE3c gi\u1ECDng v\u0103n \u0111\u1EA7u ti\xEAn c\u1EE7a b\u1EA1n. D\u01B0\u1EDBi m\u1EE9c \u0111\xF3 th\xEC ch\u01B0a \u0111\u1EE7 ch\u1EEF c\u1EE7a b\u1EA1n \u0111\u1EC3 h\u1ECDc ra \u0111i\u1EC1u g\xEC trung th\u1EF1c.",
    "settings.voice.buildProvisional": "\u0110\xE3 \u0111\u1EE7 \u0111\u1EC3 d\u1EF1ng. Th\xEAm kho\u1EA3ng {n} t\u1EEB n\u1EEFa s\u1EBD cho b\u1EA3n d\u1EF1ng m\u1ED9t h\xECnh dung \u0111\u1EA7y \u0111\u1EE7 h\u01A1n v\u1EC1 c\xE1ch b\u1EA1n vi\u1EBFt.",
    "settings.voice.buildStatus.succeeded": "\u0110\xE3 c\u1EADp nh\u1EADt Voice DNA.",
    "settings.voice.buildStatus.failed": "B\u1EA3n d\u1EF1ng ch\u01B0a ho\xE0n t\u1EA5t \u2014 h\xE3y th\u1EED l\u1EA1i.",
    "settings.voice.buildStatus.deferred": "\u0110\xE3 x\u1EBFp h\xE0ng \u2014 s\u1EBD xong trong ch\u1ED1c l\xE1t v\xE0 t\u1EF1 c\u1EADp nh\u1EADt.",
    "settings.voice.buildStatus.pending": "V\u1EABn \u0111ang d\u1EF1ng \u2014 vi\u1EC7c n\xE0y c\xF3 th\u1EC3 m\u1EA5t m\u1ED9t l\xE1t; xong s\u1EBD t\u1EF1 c\u1EADp nh\u1EADt \u1EDF \u0111\xE2y.",
    "settings.tab.extensions": "Ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng",
    "extAccess.title": "Ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng & quy\u1EC1n truy c\u1EADp",
    "extAccess.sub": "M\u1ED7i \u0111\u01A1n v\u1ECB ti\u1EC7n \xEDch \u0111\xE3 gh\xE9p v\xE0o b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y mang theo nh\u1EEFng g\xEC, v\xE0 vai tr\xF2 n\xE0o \u0111\u01B0\u1EE3c d\xF9ng. Ch\u1EC9 d\xE0nh cho qu\u1EA3n tr\u1ECB vi\xEAn.",
    "extAccess.adminOnly": "Ch\u1EC9 qu\u1EA3n tr\u1ECB vi\xEAn m\u1EDBi truy c\u1EADp \u0111\u01B0\u1EE3c ph\u1EA7n ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng.",
    "extAccess.readOnly": "Ch\u1ED7 ng\u1ED3i c\u1EE7a b\u1EA1n ch\u1EC9 \u0111\u1ECDc \u0111\u01B0\u1EE3c trang n\xE0y. Mu\u1ED1n \u0111\u1ED5i quy\u1EC1n c\u1EA7n ch\u1ED7 ng\u1ED3i \u0111\u1EA7y \u0111\u1EE7.",
    "extAccess.empty": "Ch\u01B0a c\xF3 \u0111\u01A1n v\u1ECB ti\u1EC7n \xEDch n\xE0o \u0111\u01B0\u1EE3c gh\xE9p v\xE0o b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y.",
    "extAccess.version": "Phi\xEAn b\u1EA3n {version}",
    "extAccess.openUnit": "M\u1EDF trang {name}",
    "extAccess.noPage": "{name} \u0111\xE3 \u0111\u01B0\u1EE3c gh\xE9p v\xE0o API, nh\u01B0ng b\u1EA3n d\u1EF1ng \u1EE9ng d\u1EE5ng n\xE0y kh\xF4ng c\xF3 trang cho n\xF3 \u2014 \u1EE9ng d\u1EE5ng c\xF3 l\u1EBD c\u0169 h\u01A1n m\xE1y ch\u1EE7.",
    "extAccess.brings.heading": "\u0110\u01A1n v\u1ECB n\xE0y mang theo nh\u1EEFng g\xEC",
    "extAccess.brings.objects": "\u0110\u1ED1i t\u01B0\u1EE3ng ph\xE2n quy\u1EC1n",
    "extAccess.brings.routes": "Tuy\u1EBFn \u0111\u01B0\u1EDDng d\u1EABn",
    "extAccess.brings.jobs": "T\xE1c v\u1EE5 n\u1EC1n",
    "extAccess.brings.none": "Kh\xF4ng c\xF3",
    "extAccess.grants.heading": "Ai \u0111\u01B0\u1EE3c d\xF9ng n\xF3",
    "extAccess.noObjects": "\u0110\u01A1n v\u1ECB n\xE0y kh\xF4ng \u0111\u0103ng k\xFD \u0111\u1ED1i t\u01B0\u1EE3ng ph\xE2n quy\u1EC1n n\xE0o, n\xEAn kh\xF4ng c\xF3 g\xEC \u0111\u1EC3 c\u1EA5p.",
    "extAccess.roleColumn": "Vai tr\xF2",
    "extAccess.action.read": "\u0110\u1ECDc",
    "extAccess.action.create": "T\u1EA1o",
    "extAccess.action.update": "S\u1EEDa",
    "extAccess.action.delete": "Xo\xE1",
    "extAccess.matrixCaption": "Ai \u0111\u01B0\u1EE3c l\xE0m g\xEC v\u1EDBi {object}",
    "extAccess.cell": "Cho ph\xE9p {role} {action} {object}",
    "extAccess.versionSkew": "Ng\u01B0\u1EDDi kh\xE1c \u0111\xE3 thay \u0111\u1ED5i vai tr\xF2 n\xE0y trong l\xFAc b\u1EA1n \u0111ang xem, n\xEAn thay \u0111\u1ED5i c\u1EE7a b\u1EA1n kh\xF4ng \u0111\u01B0\u1EE3c \xE1p d\u1EE5ng. C\xE1c quy\u1EC1n \u1EDF tr\xEAn hi\u1EC7n l\xE0 b\u1EA3n m\u1EDBi nh\u1EA5t \u2014 h\xE3y th\u1EF1c hi\u1EC7n l\u1EA1i n\u1EBFu b\u1EA1n v\u1EABn mu\u1ED1n.",
    "extAccess.systemRole": "Vai tr\xF2 d\u1EF1ng s\u1EB5n",
    "extAccess.nobodyReads": "Kh\xF4ng vai tr\xF2 n\xE0o \u0111\u01B0\u1EE3c \u0111\u1ECDc {object}, n\xEAn m\u1ECDi th\xE0nh vi\xEAn ch\u1EC9 th\u1EA5y m\xE0n h\xECnh tr\u1ED1ng \u1EDF n\u01A1i l\u1EBD ra l\xE0 ti\u1EC7n \xEDch n\xE0y. H\xE3y c\u1EA5p quy\u1EC1n \u0111\u1ECDc cho \xEDt nh\u1EA5t m\u1ED9t vai tr\xF2 b\xEAn d\u01B0\u1EDBi.",
    "settings.tab.users": "Ng\u01B0\u1EDDi d\xF9ng & vai tr\xF2",
    "users.title": "Ng\u01B0\u1EDDi d\xF9ng & vai tr\xF2",
    "users.sub": "M\u1EDDi th\xE0nh vi\xEAn, \u0111\u1EB7t vai tr\xF2 v\xE0 v\xF4 hi\u1EC7u ho\xE1 quy\u1EC1n truy c\u1EADp. Ch\u1EC9 qu\u1EA3n tr\u1ECB vi\xEAn.",
    "users.empty": "Ch\u01B0a c\xF3 th\xE0nh vi\xEAn n\xE0o.",
    "users.adminOnly": "Ch\u1EC9 qu\u1EA3n tr\u1ECB vi\xEAn m\u1EDBi qu\u1EA3n l\xFD \u0111\u01B0\u1EE3c th\xE0nh vi\xEAn.",
    "users.inviteTitle": "M\u1EDDi m\u1ED9t th\xE0nh vi\xEAn",
    "users.inviteSub": "Th\xEAm m\u1ED9t ng\u01B0\u1EDDi v\xE0o b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y v\xE0 ch\u1ECDn vai tr\xF2 h\u1ECD b\u1EAFt \u0111\u1EA7u v\u1EDBi.",
    "users.membersTitle": "Th\xE0nh vi\xEAn",
    "users.membersSub": "M\u1ECDi ng\u01B0\u1EDDi \u0111ang gi\u1EEF m\u1ED9t ch\u1ED7 ng\u1ED3i \u1EDF \u0111\xE2y, k\u1EC3 c\u1EA3 t\xE0i kho\u1EA3n \u0111\xE3 v\xF4 hi\u1EC7u ho\xE1.",
    "users.memberCount.one": "{count} th\xE0nh vi\xEAn",
    "users.memberCount.other": "{count} th\xE0nh vi\xEAn",
    "users.emailLabel": "Email c\u1EE7a th\xE0nh vi\xEAn m\u1EDBi",
    "users.nameLabel": "H\u1ECD t\xEAn th\xE0nh vi\xEAn m\u1EDBi",
    "users.emailPlaceholder": "name@company.com",
    "users.namePlaceholder": "H\u1ECD v\xE0 t\xEAn",
    "users.deactivateConfirmTitle": "V\xF4 hi\u1EC7u ho\xE1 {name}?",
    "users.deactivateConfirmBody": "Ng\u01B0\u1EDDi \u0111\xF3 s\u1EBD b\u1ECB \u0111\u0103ng xu\u1EA5t \u1EDF m\u1ECDi n\u01A1i v\xE0 m\u1ECDi passport Agent c\u1EE7a h\u1ECD b\u1ECB thu h\u1ED3i ngay. B\u1EA1n c\xF3 th\u1EC3 k\xEDch ho\u1EA1t l\u1EA1i sau, nh\u01B0ng h\u1ECD s\u1EBD ph\u1EA3i \u0111\u0103ng nh\u1EADp l\u1EA1i.",
    "users.deactivateAgentConfirmBody": "\u0110\xE2y l\xE0 danh t\xEDnh Agent c\u1EE7a kh\xF4ng gian l\xE0m vi\u1EC7c. V\xF4 hi\u1EC7u ho\xE1 n\xF3 s\u1EBD d\u1EEBng m\u1ECDi t\xE1c v\u1EE5 ch\u1EA1y m\xE0 kh\xF4ng c\xF3 ng\u01B0\u1EDDi \u0111\u1EE9ng sau, k\u1EC3 c\u1EA3 ti\u1EC7n \xEDch m\u1EDF r\u1ED9ng, cho \u0111\u1EBFn khi b\u1EA1n k\xEDch ho\u1EA1t l\u1EA1i. Kh\xF4ng ai m\u1EA5t quy\u1EC1n truy c\u1EADp \u2014 n\xF3 kh\xF4ng \u0111\u0103ng nh\u1EADp \u1EDF \u0111\xE2u c\u1EA3.",
    "users.agentSeat": "Agent",
    "users.agentSeatRole": "H\xE0nh \u0111\u1ED9ng theo passport, kh\xF4ng theo vai tr\xF2",
    "users.roleLabel": "Vai tr\xF2 cho th\xE0nh vi\xEAn m\u1EDBi",
    "users.invite": "M\u1EDDi",
    "users.setRole": "\u0110\u1EB7t vai tr\xF2\u2026",
    "users.setRoleFor": "\u0110\u1EB7t vai tr\xF2 cho {name}",
    "users.rolesHeld": "\u0110ang gi\u1EEF {roles}. Ch\u1ECDn m\u1ED9t vai tr\xF2 s\u1EBD thay th\u1EBF t\u1EA5t c\u1EA3",
    "users.deactivate": "V\xF4 hi\u1EC7u ho\xE1",
    "users.reactivate": "K\xEDch ho\u1EA1t l\u1EA1i",
    "users.status.active": "\u0110ang ho\u1EA1t \u0111\u1ED9ng",
    "users.status.deactivated": "\u0110\xE3 v\xF4 hi\u1EC7u ho\xE1",
    "users.status.suspended": "\u0110\xE3 t\u1EA1m kho\xE1",
    "users.role.admin": "Qu\u1EA3n tr\u1ECB",
    "users.role.manager": "Qu\u1EA3n l\xFD",
    "users.role.rep": "Nh\xE2n vi\xEAn kinh doanh",
    "users.role.read_only": "Ch\u1EC9 \u0111\u1ECDc",
    "users.role.ops": "V\u1EADn h\xE0nh",
    "users.link.action": "L\u1EA5y li\xEAn k\u1EBFt \u0111\u1EB7t m\u1EADt kh\u1EA9u",
    "users.link.title": "Li\xEAn k\u1EBFt \u0111\u1EB7t m\u1EADt kh\u1EA9u cho {name}",
    "users.link.pending": "\u0110ang t\u1EA1o li\xEAn k\u1EBFt\u2026",
    // Two sentences, no dash (VOICE-RULE-5).
    "users.link.body": "H\xE3y g\u1EEDi li\xEAn k\u1EBFt n\xE0y cho th\xE0nh vi\xEAn qua m\u1ED9t k\xEAnh b\u1EA1n tin t\u01B0\u1EDFng. N\xF3 ch\u1EC9 d\xF9ng \u0111\u01B0\u1EE3c m\u1ED9t l\u1EA7n v\xE0 ch\u1EC9 hi\u1EC7n l\xFAc n\xE0y. \u0110\xF3ng \u0111i r\u1ED3i b\u1EA1n v\u1EABn t\u1EA1o \u0111\u01B0\u1EE3c li\xEAn k\u1EBFt m\u1EDBi t\u1EEB d\xF2ng c\u1EE7a h\u1ECD.",
    "users.link.urlLabel": "Li\xEAn k\u1EBFt \u0111\u1EB7t m\u1EADt kh\u1EA9u",
    "users.link.copy": "Sao ch\xE9p li\xEAn k\u1EBFt",
    "users.link.copied": "\u0110\xE3 sao ch\xE9p",
    "users.link.copyFailed": "Kh\xF4ng t\u1EF1 sao ch\xE9p \u0111\u01B0\u1EE3c. H\xE3y b\xF4i \u0111en li\xEAn k\u1EBFt r\u1ED3i sao ch\xE9p.",
    "users.link.expires": "H\u1EBFt h\u1EA1n {when}.",
    "users.link.failed": "\u0110\xE3 t\u1EA1o \u0111\u01B0\u1EE3c th\xE0nh vi\xEAn nh\u01B0ng ch\u01B0a t\u1EA1o \u0111\u01B0\u1EE3c li\xEAn k\u1EBFt. H\u1ECD ch\u01B0a \u0111\u0103ng nh\u1EADp \u0111\u01B0\u1EE3c cho \u0111\u1EBFn khi b\u1EA1n g\u1EEDi cho h\u1ECD m\u1ED9t li\xEAn k\u1EBFt.",
    "users.link.offline": "Kh\xF4ng k\u1EBFt n\u1ED1i \u0111\u01B0\u1EE3c t\u1EDBi m\xE1y ch\u1EE7. H\xE3y ki\u1EC3m tra k\u1EBFt n\u1ED1i r\u1ED3i th\u1EED l\u1EA1i.",
    "users.link.retry": "Th\u1EED l\u1EA1i",
    "users.link.done": "Xong",
    "settings.companyKicker": "Tri th\u1EE9c c\xF4ng ty",
    "settings.companyTitle": "Nh\u1EEFng g\xEC Margince bi\u1EBFt v\u1EC1 c\xF4ng ty b\u1EA1n",
    "settings.companySub": "Gi\u1EEF cho b\u1ED1i c\u1EA3nh kinh doanh chung \u2014 n\u1EC1n cho so\u1EA1n nh\xE1p, b\xE1o gi\xE1, t\xECm ki\u1EBFm v\xE0 Agent c\xF3 ki\u1EC3m so\xE1t \u2014 lu\xF4n ch\xEDnh x\xE1c. M\u1ED7i nh\u1EADn \u0111\u1ECBnh \u0111\u1EC1u g\u1EAFn v\u1EDBi ai \u0111\xE3 cung c\u1EA5p v\xE0 ngu\u1ED3n t\u1EEB \u0111\xE2u.",
    "settings.companyTrust": "Ch\u1EC9 tri th\u1EE9c \u0111\xE3 x\xE1c nh\u1EADn \u2014 v\u0103n b\u1EA3n website kh\xF4ng bao gi\u1EDD tr\u1EDF th\xE0nh ch\u1EC9 d\u1EABn.",
    "settings.companyConfirmed": "nh\u1EADn \u0111\u1ECBnh \u0111\xE3 x\xE1c nh\u1EADn",
    "settings.companyWebsite": "Website c\xF4ng khai c\u1EE7a c\xF4ng ty",
    "settings.companyWebsiteRequired": "H\xE3y th\xEAm website c\xF4ng ty tr\u01B0\u1EDBc khi l\xE0m m\u1EDBi.",
    "settings.companyRefresh": "L\xE0m m\u1EDBi t\u1EEB website",
    "settings.companyEssentials": "Ba \u0111i\u1EC1u c\u1ED1t l\xF5i",
    "settings.companyPositioning": "\u0110\u1ECBnh v\u1ECB, ng\u01B0\u1EDDi mua v\xE0 c\xE1ch b\xE1n h\xE0ng",
    "settings.companyIdentity": "Danh t\xEDnh v\xE0 th\xF4ng tin ph\xE1p l\xFD",
    "settings.companyViewSource": "Xem ngu\u1ED3n",
    "settings.companySave": "L\u01B0u b\u1ED1i c\u1EA3nh c\xF4ng ty",
    "settings.companySaved": "\u0110\xE3 l\u01B0u",
    "settings.companyRefreshUnreadable": "Ch\xFAng t\xF4i \u0111\xE3 m\u1EA5t d\u1EA5u l\u01B0\u1EE3t \u0111\u1ECDc website n\xE0y. H\xE3y b\u1EAFt \u0111\u1EA7u l\xE0m m\u1EDBi l\u1EA1i.",
    "settings.companyRefreshStale": "\u0110\u1EC1 xu\u1EA5t t\u1EEB website \u0111\xE3 \u0111\u1ED5i. H\xE3y xem l\u1EA1i b\u1EA3n so s\xE1nh m\u1EDBi tr\u01B0\u1EDBc khi \xE1p d\u1EE5ng.",
    "settings.companyRefreshReview": "So s\xE1nh v\u1EDBi website",
    "settings.companyRefreshReady": "Xem nh\u1EEFng g\xEC \u0111\xE3 \u0111\u1ED5i",
    "settings.companyRefreshReading": "\u0110ang \u0111\u1ECDc v\xE0 \u0111\u1ED1i chi\u1EBFu website c\u1EE7a b\u1EA1n\u2026",
    "settings.companyCoverage": "\u0111\u1ED9 ph\u1EE7 trang",
    "settings.companyResolveAll": "H\xE3y ch\u1ECDn k\u1EBFt qu\u1EA3 cho m\u1ECDi xung \u0111\u1ED9t v\u1EDBi gi\xE1 tr\u1ECB do ng\u01B0\u1EDDi \u0111\u1EB7t.",
    "settings.companyApplyRefresh": "\xC1p d\u1EE5ng thay \u0111\u1ED5i \u0111\xE3 ch\u1ECDn",
    "settings.companySelectChange": "Ch\u1ECDn thay \u0111\u1ED5i cho {field}",
    "settings.companyCurrent": "Gi\xE1 tr\u1ECB \u0111\xE3 x\xE1c nh\u1EADn hi\u1EC7n t\u1EA1i",
    "settings.companyWebsiteProposal": "\u0110\u1EC1 xu\u1EA5t t\u1EEB website",
    "settings.companyClass.new": "M\u1EDBi",
    "settings.companyClass.machine_change": "Website \u0111\xE3 \u0111\u1ED5i",
    "settings.companyClass.human_conflict": "C\u1EA7n b\u1EA1n quy\u1EBFt \u0111\u1ECBnh",
    "settings.companyClass.unchanged": "Kh\xF4ng \u0111\u1ED5i",
    "settings.companyResolution.keep_current": "Gi\u1EEF hi\u1EC7n t\u1EA1i",
    "settings.companyResolution.accept_proposal": "Nh\u1EADn theo website",
    "settings.companyResolution.use_value": "D\xF9ng gi\xE1 tr\u1ECB t\xF4i \u0111\xE3 s\u1EEDa",
    "settings.companyManualKicker": "Thi\u1EBFt l\u1EADp th\u1EE7 c\xF4ng, ri\xEAng t\u01B0",
    "settings.companyManualTitle": "Cho Margince bi\u1EBFt nh\u1EEFng \u0111i\u1EC1u c\u1ED1t l\xF5i",
    "settings.companyManualSub": "B\u1EA3n tri\u1EC3n khai n\xE0y kh\xF4ng b\u1EADt vi\u1EC7c \u0111\u1ECDc website. Ba c\xE2u tr\u1EA3 l\u1EDDi sau \u0111\xE3 \u0111\u1EE7 \u0111\u1EC3 t\u1EA1o b\u1ED1i c\u1EA3nh c\xF4ng ty h\u1EEFu \xEDch, kh\xF4ng g\u1ECDi m\xF4 h\xECnh v\xE0 kh\xF4ng c\xF3 y\xEAu c\u1EA7u ra b\xEAn ngo\xE0i.",
    "settings.companyCreateWorkspace": "T\u1EA1o b\u1ED1i c\u1EA3nh c\xF4ng ty",
    "product.title": "S\u1EA3n ph\u1EA9m",
    "product.settingsSub": "C\xE1c m\u1EE5c b\u1EA3ng gi\xE1 m\xE0 d\xF2ng b\xE1o gi\xE1 ch\u1EE5p l\u1EA1i gi\xE1 tr\u1ECB t\u1EEB \u0111\xF3.",
    "product.open": "M\u1EDF s\u1EA3n ph\u1EA9m",
    "product.new": "S\u1EA3n ph\u1EA9m m\u1EDBi",
    "product.edit": "S\u1EEDa s\u1EA3n ph\u1EA9m",
    "product.archive": "L\u01B0u tr\u1EEF s\u1EA3n ph\u1EA9m",
    "product.archiveConfirm": "L\u01B0u tr\u1EEF s\u1EA3n ph\u1EA9m n\xE0y? C\xE1c d\xF2ng b\xE1o gi\xE1 hi\u1EC7n c\xF3 v\u1EABn gi\u1EEF b\u1EA3n ch\u1EE5p gi\xE1 c\u1EE7a ch\xFAng.",
    "product.name": "T\xEAn",
    "product.sku": "SKU",
    "product.description": "M\xF4 t\u1EA3",
    "product.unit": "\u0110\u01A1n v\u1ECB",
    "product.unitPrice": "\u0110\u01A1n gi\xE1",
    "product.currency": "Ti\u1EC1n t\u1EC7",
    "product.taxRate": "Thu\u1EBF su\u1EA5t m\u1EB7c \u0111\u1ECBnh %",
    "product.active": "\u0110ang b\xE1n",
    "product.activeFilter": "Ch\u1EC9 \u0111ang b\xE1n",
    "product.activeFilterAll": "T\u1EA5t c\u1EA3",
    "product.inactive": "Ng\u1EEBng b\xE1n",
    "product.archived": "\u0110\xE3 l\u01B0u tr\u1EEF",
    "product.sortName": "T\xEAn",
    "product.sortCreated": "M\u1EDBi nh\u1EA5t",
    "product.empty": "Ch\u01B0a c\xF3 s\u1EA3n ph\u1EA9m n\xE0o.",
    "template.title": "M\u1EABu b\xE1o gi\xE1",
    "template.settingsSub": "B\u1ED1 c\u1EE5c PDF DE/EN c\xF3 th\u01B0\u01A1ng hi\u1EC7u cho b\xE1o gi\xE1.",
    "template.open": "M\u1EDF m\u1EABu b\xE1o gi\xE1",
    "template.new": "M\u1EABu m\u1EDBi",
    "template.edit": "S\u1EEDa m\u1EABu",
    "template.archive": "L\u01B0u tr\u1EEF m\u1EABu",
    "template.archiveConfirm": "L\u01B0u tr\u1EEF m\u1EABu n\xE0y? C\xE1c b\xE1o gi\xE1 tham chi\u1EBFu t\u1EDBi m\u1EABu n\xE0y s\u1EBD quay v\u1EC1 m\u1EABu m\u1EB7c \u0111\u1ECBnh c\u1EE7a ng\xF4n ng\u1EEF.",
    "template.name": "T\xEAn",
    "template.locale": "Ng\xF4n ng\u1EEF",
    "template.isDefault": "M\u1EB7c \u0111\u1ECBnh cho ng\xF4n ng\u1EEF n\xE0y",
    "template.header": "Ch\u1EEF \u0111\u1EA7u trang",
    "template.footer": "Ch\u1EEF ch\xE2n trang",
    "template.localeFilter": "Ng\xF4n ng\u1EEF",
    "template.localeFilterAll": "T\u1EA5t c\u1EA3 ng\xF4n ng\u1EEF",
    "template.localeDE": "Ti\u1EBFng \u0110\u1EE9c (DE)",
    "template.localeEN": "Ti\u1EBFng Anh (US)",
    "template.sortName": "T\xEAn",
    "template.empty": "Ch\u01B0a c\xF3 m\u1EABu b\xE1o gi\xE1 n\xE0o.",
    "tools.title": "C\xF4ng c\u1EE5 Agent",
    "tools.sub": "B\u1EC1 m\u1EB7t c\xF3 ki\u1EC3m so\xE1t m\xE0 m\u1ED9t passport g\u1ECDi \u0111\u01B0\u1EE3c \u2014 \u0111\xFAng danh s\xE1ch m\xE0 m\u1ED9t client MCP th\u1EA5y.",
    "tools.col.tool": "C\xF4ng c\u1EE5",
    "tools.col.verb": "Thao t\xE1c",
    "tools.col.scope": "Ph\u1EA1m vi",
    "tools.col.tier": "B\u1EADc",
    "tools.col.egress": "Ra ngo\xE0i",
    "tools.egress": "c\xF3 g\u1ECDi ra ngo\xE0i",
    "tools.scopeAll": "M\u1ECDi passport",
    "tools.scopedTo": "{label} g\u1ECDi \u0111\u01B0\u1EE3c",
    "tools.unreachable": "ch\u01B0a \u0111\u01B0\u1EE3c c\u1EA5p ph\u1EA1m vi",
    "aiusage.title": "M\u1EE9c d\xF9ng v\xE0 h\u1EA1n m\u1EE9c AI",
    "aiusage.sub": "Ho\xE1 \u0111\u01A1n c\u1EE7a ch\xEDnh b\u1EA1n, hi\u1EC7n r\xF5 \u2014 theo t\u1EEBng t\xE1c v\u1EE5 v\xE0 b\u1EADc, t\xEDnh b\u1EB1ng token.",
    "aiusage.budget": "{spent} tr\xEAn {budget} token \xB7 {pct}%",
    "aiusage.budgetMeter": "Ng\xE2n s\xE1ch token h\u1EB1ng th\xE1ng \u0111\xE3 d\xF9ng",
    "aiusage.band.normal": "b\xECnh th\u01B0\u1EDDng",
    "aiusage.band.degraded": "ch\u1EBF \u0111\u1ED9 ti\u1EBFt ki\u1EC7m",
    "aiusage.band.queued": "\u0111\xE3 ch\u1EA1m h\u1EA1n m\u1EE9c \u2014 AI ch\u1EA1y n\u1EC1n b\u1ECB x\u1EBFp h\xE0ng",
    "aiusage.band.unknown": "kh\xF4ng r\xF5 tr\u1EA1ng th\xE1i h\u1EA1n m\u1EE9c",
    "aiusage.col.task": "T\xE1c v\u1EE5",
    "aiusage.col.tier": "B\u1EADc",
    "aiusage.col.calls": "L\u01B0\u1EE3t g\u1ECDi",
    "aiusage.col.cached": "\u0110\xE3 cache",
    "aiusage.col.tokensIn": "Token v\xE0o",
    "aiusage.col.tokensOut": "Token ra",
    "aiusage.col.cost": "Chi ph\xED \u01B0\u1EDBc t\xEDnh",
    "aiusage.costNote": "Chi ph\xED l\xE0 \u01B0\u1EDBc t\xEDnh theo m\u1EE9c gi\xE1 \u0111\xE3 c\u1EA5u h\xECnh.",
    "aiusage.days.show": "Hi\u1EC7n theo ng\xE0y",
    "aiusage.days.hide": "\u1EA8n ph\u1EA7n theo ng\xE0y",
    "aiusage.empty": "Kh\xF4ng c\xF3 l\u01B0\u1EE3t g\u1ECDi AI n\xE0o trong kho\u1EA3ng n\xE0y.",
    "aiusage.prevMonth": "Th\xE1ng tr\u01B0\u1EDBc",
    "aiusage.nextMonth": "Th\xE1ng sau",
    "aibanner.degraded": "AI \u0111ang ch\u1EA1y \u1EDF ch\u1EBF \u0111\u1ED9 ti\u1EBFt ki\u1EC7m.",
    "aibanner.queued": "\u0110\xE3 ch\u1EA1m h\u1EA1n m\u1EE9c AI \u2014 AI ch\u1EA1y n\u1EC1n b\u1ECB x\u1EBFp h\xE0ng.",
    "aibanner.unknown": "Kh\xF4ng nh\u1EADn di\u1EC7n \u0111\u01B0\u1EE3c tr\u1EA1ng th\xE1i h\u1EA1n m\u1EE9c AI.",
    "aibanner.link": "Xem m\u1EE9c d\xF9ng",
    "aibanner.dismiss": "B\u1ECF qua",
    "aicalls.title": "D\u1EA5u v\u1EBFt l\u01B0\u1EE3t g\u1ECDi AI",
    "aicalls.sub": "M\u1ECDi l\u01B0\u1EE3t g\u1ECDi m\xF4 h\xECnh \u2014 danh t\xEDnh \u0111\u1ECBnh tuy\u1EBFn, token, s\u1ED1 l\u1EA7n th\u1EED l\u1EA1i, n\u1ED9i dung \u0111\xE3 ghi.",
    "aicalls.col.when": "L\xFAc",
    "aicalls.col.task": "T\xE1c v\u1EE5",
    "aicalls.col.model": "M\xF4 h\xECnh",
    "aicalls.col.tokens": "Token",
    "aicalls.col.latency": "\u0110\u1ED9 tr\u1EC5",
    "aicalls.ms": "{value} ms",
    "aicalls.badge.cacheHit": "tr\xFAng cache",
    "aicalls.badge.degraded": "gi\u1EA3m c\u1EA5p",
    "aicalls.badge.retries": "th\u1EED l\u1EA1i \xD7{count}",
    "aicalls.filter.all": "M\u1ECDi t\xE1c v\u1EE5",
    "aicalls.loadMore": "T\u1EA3i th\xEAm",
    "aicalls.empty": "Ch\u01B0a ghi nh\u1EADn l\u01B0\u1EE3t g\u1ECDi AI n\xE0o.",
    "aicalls.detail.identity": "Ph\u1EE5c v\u1EE5 b\u1EB1ng {served} qua {provider} (c\u1EA5u h\xECnh: {configured})",
    "aicalls.detail.source": "Ngu\u1ED3n danh t\xEDnh ph\u1EE5c v\u1EE5: {source}",
    "aicalls.detail.context": "Ng\u1EEF c\u1EA3nh \u0111\u01B0a v\xE0o: {scopes}",
    "aicalls.detail.contextNone": "Kh\xF4ng \u0111\u01B0a ng\u1EEF c\u1EA3nh c\xF4ng ty n\xE0o v\xE0o",
    "aicalls.detail.attempts": "S\u1ED1 l\u1EA7n th\u1EED",
    "aicalls.detail.request": "N\u1ED9i dung y\xEAu c\u1EA7u",
    "aicalls.detail.response": "N\u1ED9i dung ph\u1EA3n h\u1ED3i",
    "aicalls.payload.off": "Vi\u1EC7c ghi n\u1ED9i dung \u0111ang t\u1EAFt \u2014 h\xE3y \u0111\u1EB7t ai.capture_payloads: true trong margince.yaml \u0111\u1EC3 ghi l\u1EA1i n\u1ED9i dung y\xEAu c\u1EA7u v\xE0 ph\u1EA3n h\u1ED3i.",
    "aicalls.payload.none": "Kh\xF4ng c\xF3 n\u1ED9i dung n\xE0o \u0111\u01B0\u1EE3c ghi cho l\u01B0\u1EE3t g\u1ECDi n\xE0y.",
    "aiexport.button": "Xu\u1EA5t th\xE0nh k\u1ECBch b\u1EA3n ki\u1EC3m \u0111\u1ECBnh",
    "aiexport.title": "Xu\u1EA5t l\u01B0\u1EE3t ch\u1EA1y th\xE0nh k\u1ECBch b\u1EA3n ki\u1EC3m \u0111\u1ECBnh",
    "aiexport.nameLabel": "T\xEAn k\u1ECBch b\u1EA3n",
    "aiexport.checklist": "B\xED m\u1EADt \u0111\xE3 \u0111\u01B0\u1EE3c lo\u1EA1i b\u1ECF l\xFAc ghi nh\u1EADn. D\u1EEF li\u1EC7u c\xE1 nh\xE2n th\xEC KH\xD4NG \u2014 h\xE3y r\xE0 so\xE1t v\xE0 g\u1EE1 d\u1EEF li\u1EC7u c\xE1 nh\xE2n, r\u1ED3i thay sanitized_by tr\u01B0\u1EDBc khi \u0111\u01B0a t\u1EC7p n\xE0y v\xE0o kho.",
    "aiexport.copy": "Sao ch\xE9p YAML",
    "aiexport.copied": "\u0110\xE3 sao ch\xE9p",
    "aiexport.download": "T\u1EA3i xu\u1ED1ng .yaml",
    "aiexport.copyFailed": "Sao ch\xE9p th\u1EA5t b\u1EA1i \u2014 h\xE3y d\xF9ng ph\u1EA7n xem tr\u01B0\u1EDBc ho\u1EB7c t\u1EA3i xu\u1ED1ng.",
    "aiexport.close": "\u0110\xF3ng",
    "aiexport.previewLabel": "Xem tr\u01B0\u1EDBc k\u1ECBch b\u1EA3n",
    "aiexport.responseLabel": "Ph\u1EA3n h\u1ED3i c\u1EE7a m\xF4 h\xECnh",
    "countdown.minutesSeconds": "{minutes} ph\xFAt {seconds} gi\xE2y",
    "countdown.expired": "\u0110\xE3 h\u1EBFt h\u1EA1n",
    // Quotas & attainment (RD-T06): human-set revenue targets with
    // server-computed attainment, surfaced under the Reports "Quotas" segment.
    "quotas.tab": "Ch\u1EC9 ti\xEAu",
    "quotas.sub": "m\u1EE5c ti\xEAu doanh thu \u2014 do ng\u01B0\u1EDDi \u0111\u1EB7t, m\u1EE9c \u0111\u1EA1t do h\u1EC7 th\u1ED1ng t\xEDnh",
    "quotas.role.owner": "Ch\u1EC9 ti\xEAu c\xE1 nh\xE2n",
    "quotas.role.team": "Ch\u1EC9 ti\xEAu nh\xF3m",
    "quotas.periodRange": "{start} \u2013 {end}",
    "quotas.empty.title": "Ch\u01B0a \u0111\u1EB7t ch\u1EC9 ti\xEAu",
    "quotas.empty.body": "Ch\u1EC9 ti\xEAu l\xE0 m\u1EE5c ti\xEAu do con ng\u01B0\u1EDDi \u0111\u1EB7t \u2014 ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch hay nh\xF3m, k\u1EF3, s\u1ED1 ti\u1EC1n. H\u1EC7 th\u1ED1ng kh\xF4ng \u0111o\xE1n thay b\u1EA1n. H\xE3y \u0111\u1EB7t m\u1ED9t m\u1EE5c ti\xEAu \u0111\u1EC3 b\u1EAFt \u0111\u1EA7u theo d\xF5i m\u1EE9c \u0111\u1EA1t t\u1EEB c\xE1c deal \u0111\xE3 th\u1EAFng.",
    "quotas.empty.cta": "\u0110\u1EB7t m\u1EE5c ti\xEAu",
    "quotas.attained": "\u0111\xE3 \u0111\u1EA1t",
    "quotas.closedWon": "\u0110\xE3 th\u1EAFng trong k\u1EF3 n\xE0y",
    "quotas.target": "M\u1EE5c ti\xEAu",
    "quotas.gap": "Kho\u1EA3ng c\xE1ch t\u1EDBi m\u1EE5c ti\xEAu",
    "quotas.baseCurrencyNote": "S\u1ED1 li\u1EC7u t\xEDnh theo ti\u1EC1n t\u1EC7 g\u1ED1c c\u1EE7a t\u1ED5 ch\u1EE9c ({currency}).",
    "quotas.pace.ahead": "V\u01B0\u1EE3t ti\u1EBFn \u0111\u1ED9 \u2014 \u0111\xE3 \u0111\u1EA1t {pct}% trong khi k\u1EF3 \u0111\xE3 tr\xF4i {pace}%.",
    "quotas.pace.behind": "Ch\u1EADm ti\u1EBFn \u0111\u1ED9 \u2014 \u0111\xE3 \u0111\u1EA1t {pct}% trong khi k\u1EF3 \u0111\xE3 tr\xF4i {pace}%.",
    "quotas.pace.met": "\u0110\xE3 \u0111\u1EA1t m\u1EE5c ti\xEAu \u2014 {pct}%.",
    "quotas.computed": "t\xEDnh \u1EDF ph\xEDa m\xE1y ch\u1EE7",
    "quotas.contributing.title": "Nh\u1EEFng g\xEC \u0111\u01B0\u1EE3c t\xEDnh v\xE0o m\u1EE9c \u0111\u1EA1t",
    "quotas.contributing.subtitle": "deal \u0111\xE3 th\u1EAFng \xB7 gi\xE1 tr\u1ECB quy v\u1EC1 ti\u1EC1n t\u1EC7 g\u1ED1c trong k\u1EF3",
    "quotas.contributing.deal": "Deal",
    "quotas.contributing.amount": "S\u1ED1 ti\u1EC1n \u0111\u01B0\u1EE3c t\xEDnh",
    "quotas.contributing.total": "T\u1ED5ng \u0111\u01B0\u1EE3c t\xEDnh",
    "quotas.contributing.caption": "Ti\u1EC1n t\u1EC7 g\u1ED1c \xB7 kh\xF4ng t\xEDnh deal \u0111ang m\u1EDF / \u0111\xE3 thua / b\u1ECB lo\u1EA1i tr\u1EEB",
    "quotas.explain.formula": "m\u1EE9c \u0111\u1EA1t = \u03A3(gi\xE1 tr\u1ECB g\u1ED1c c\u1EE7a deal \u0111\xE3 th\u1EAFng) \xF7 m\u1EE5c ti\xEAu, ch\xEDnh x\xE1c \u0111\u1EBFn t\u1EEBng xu",
    "quotas.explain.closedWon": "\u0111\xE3 th\u1EAFng = {sum} ({count} deal trong k\u1EF3)",
    "quotas.explain.target": "m\u1EE5c ti\xEAu = {target} (do ng\u01B0\u1EDDi \u0111\u1EB7t)",
    "quotas.explain.result": "m\u1EE9c \u0111\u1EA1t = {sum} \xF7 {target} = {pct}%",
    "quotas.explain.exclusions": "kh\xF4ng t\xEDnh deal \u0111ang m\u1EDF / \u0111\xE3 thua / b\u1ECB lo\u1EA1i tr\u1EEB; ch\u1EC9 d\xF9ng ph\u1EA7n l\xF5i s\u1EA1ch",
    "quotas.scopeNote.title": "Ch\u1EC9 ti\xEAu n\xE0y c\u1ED1 \xFD l\xE0 g\xEC",
    "quotas.scopeNote.flag": "n\xEAu r\xF5, kh\xF4ng gi\u1EA5u",
    "quotas.scopeNote.body": "M\u1EE5c ti\xEAu do con ng\u01B0\u1EDDi \u0111\u1EB7t \u2014 AI kh\xF4ng bao gi\u1EDD t\u1EF1 ngh\u0129 ra con s\u1ED1 ch\u1EC9 ti\xEAu. M\u1EE9c \u0111\u1EA1t \u0111\u01B0\u1EE3c t\xEDnh t\u1EEB gi\xE1 tr\u1ECB g\u1ED1c c\u1EE7a c\xE1c deal \u0111\xE3 th\u1EAFng v\xE0 ki\u1EC3m to\xE1n \u0111\u01B0\u1EE3c \u0111\u1EA7y \u0111\u1EE7. Ch\u01B0a c\xF3 m\u1EE5c ti\xEAu do AI \u0111\u1EB7t, ch\u01B0a c\xF3 vi\u1EC7c t\u1EF1 \u0111i\u1EC1n d\u1EF1 b\xE1o v\xE0o ch\u1EC9 ti\xEAu, v\xE0 c\u0169ng ch\u01B0a c\xF3 b\u1ED9 m\xE1y t\xEDnh l\u01B0\u01A1ng th\u01B0\u1EDFng hay hoa h\u1ED3ng.",
    "quotas.target.title": "M\u1EE5c ti\xEAu c\u1EE7a k\u1EF3",
    "quotas.target.new": "\u0110\u1EB7t m\u1EE5c ti\xEAu",
    "quotas.target.edit": "S\u1EEDa m\u1EE5c ti\xEAu",
    "quotas.target.save": "L\u01B0u m\u1EE5c ti\xEAu",
    "quotas.target.note": "Vi\u1EC7c s\u1EEDa ghi l\u1EA1i m\u1ED9t gi\xE1 tr\u1ECB do ng\u01B0\u1EDDi nh\u1EADp v\xE0 ghi nh\u1EADn thay \u0111\u1ED5i. M\u1EE9c \u0111\u1EA1t s\u1EBD \u0111\u01B0\u1EE3c t\xEDnh l\u1EA1i theo gi\xE1 tr\u1ECB m\u1EDBi.",
    "quotas.target.sideFixed": "Ch\u1EC9 ti\xEAu \u0111\xE3 g\u1EAFn cho c\xE1 nh\xE2n hay nh\xF3m th\xEC kh\xF4ng \u0111\u1ED5i \u0111\u01B0\u1EE3c \u2014 mu\u1ED1n \u0111\u1ED5i th\xEC l\u01B0u tr\u1EEF r\u1ED3i t\u1EA1o l\u1EA1i.",
    "quotas.side.label": "Giao cho",
    "quotas.side.owner": "Ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch",
    "quotas.side.team": "Nh\xF3m",
    "quotas.owner": "Ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch",
    "quotas.team": "Nh\xF3m",
    "quotas.pickOwner": "Ch\u1ECDn ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch\u2026",
    "quotas.pickTeam": "Ch\u1ECDn nh\xF3m\u2026",
    "quotas.amountHint": "S\u1ED1 euro ch\u1EB5n \u2014 kh\xF4ng c\xF3 ph\u1EA7n th\u1EADp ph\xE2n",
    "quotas.periodStart": "B\u1EAFt \u0111\u1EA7u k\u1EF3",
    "quotas.periodEnd": "K\u1EBFt th\xFAc k\u1EF3",
    "quotas.amount": "S\u1ED1 ti\u1EC1n m\u1EE5c ti\xEAu",
    "quotas.currency": "Ti\u1EC1n t\u1EC7",
    "quotas.err.targetZero": "Ch\u1EC9 ti\xEAu n\xE0y ch\u01B0a c\xF3 m\u1EE5c ti\xEAu",
    "quotas.err.computeFailed": "Kh\xF4ng t\xEDnh \u0111\u01B0\u1EE3c m\u1EE9c \u0111\u1EA1t",
    "quotas.err.ownerXorTeam": "H\xE3y ch\u1ECDn \u0111\xFAng m\u1ED9t: ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch ho\u1EB7c nh\xF3m.",
    "quotas.archive.title": "L\u01B0u tr\u1EEF ch\u1EC9 ti\xEAu",
    "quotas.archive.confirm": "L\u01B0u tr\u1EEF s\u1EBD \u0111\u01B0a ch\u1EC9 ti\xEAu n\xE0y ra kh\u1ECFi danh s\xE1ch v\xE0 ng\u1EEBng theo d\xF5i m\u1EE9c \u0111\u1EA1t. Ch\u1EC9 ti\xEAu \u0111\xE3 l\u01B0u tr\u1EEF th\xEC kh\xF4ng s\u1EEDa \u0111\u01B0\u1EE3c.",
    "settings.tab.installation": "C\xE0i \u0111\u1EB7t h\u1EC7 th\u1ED1ng",
    "settings.tab.capture": "Thu th\u1EADp",
    "installationSettings.orgTitle": "T\u1ED5 ch\u1EE9c",
    "installationSettings.orgSub": "T\xEAn c\u1EE7a b\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y v\xE0 m\xFAi gi\u1EDD d\xF9ng \u0111\u1EC3 t\xEDnh m\u1ECDi k\u1EF3 b\xE1o c\xE1o.",
    "installationSettings.currencyTitle": "Ti\u1EC1n t\u1EC7",
    "installationSettings.currencySub": "\u0110\u01A1n v\u1ECB ti\u1EC1n t\u1EC7 duy nh\u1EA5t m\xE0 m\u1ECDi s\u1ED1 li\u1EC7u t\u1ED5ng h\u1EE3p quy \u0111\u1ED5i v\u1EC1.",
    "installationSettings.name": "T\xEAn t\u1ED5 ch\u1EE9c",
    "installationSettings.nameHint": "Hi\u1EC3n th\u1ECB \u1EDF m\u1ECDi n\u01A1i s\u1EA3n ph\u1EA9m g\u1ECDi t\xEAn t\u1ED5 ch\u1EE9c c\u1EE7a b\u1EA1n.",
    "installationSettings.timezone": "M\xFAi gi\u1EDD b\xE1o c\xE1o",
    "installationSettings.timezoneHint": "T\xEAn m\xFAi gi\u1EDD IANA (v\xED d\u1EE5 Europe/Berlin). Ranh gi\u1EDBi k\u1EF3 c\u1EE7a m\u1ECDi b\xE1o c\xE1o \u0111\u01B0\u1EE3c t\xEDnh theo m\xFAi gi\u1EDD n\xE0y, t\xE1ch bi\u1EC7t v\u1EDBi m\xFAi gi\u1EDD hi\u1EC3n th\u1ECB c\u1EE7a ri\xEAng b\u1EA1n.",
    "installationSettings.baseCurrency": "\u0110\u01A1n v\u1ECB ti\u1EC1n t\u1EC7 c\u01A1 s\u1EDF",
    "installationSettings.baseCurrencyHint": "M\xE3 ISO-4217 m\xE0 m\u1ECDi s\u1ED1 ti\u1EC1n \u0111\u01B0\u1EE3c quy \u0111\u1ED5i v\u1EC1 khi t\u1ED5ng h\u1EE3p. C\xF3 th\u1EC3 thay \u0111\u1ED5i cho \u0111\u1EBFn khi giao d\u1ECBch \u0111\u1EA7u ti\xEAn \u0111\u01B0\u1EE3c quy \u0111\u1ED5i theo n\xF3.",
    "installationSettings.baseCurrencyLocked": "\u0110\xE3 kho\xE1: \u0111\xE3 c\xF3 giao d\u1ECBch \u0111\u01B0\u1EE3c quy \u0111\u1ED5i theo \u0111\u01A1n v\u1ECB ti\u1EC1n t\u1EC7 n\xE0y, n\xEAn vi\u1EC7c thay \u0111\u1ED5i s\u1EBD l\xE0m sai l\u1EC7ch m\u1ECDi s\u1ED1 li\u1EC7u t\u1ED5ng h\u1EE3p d\u1EF1a tr\xEAn ch\xFAng.",
    "installationSettings.save": "L\u01B0u",
    "captureSettings.title": "Thu th\u1EADp",
    "captureSettings.sub": "C\xE1ch c\xE1c c\xF4ng ty v\xE0 contact \u0111\xE3 thu th\u1EADp \u0111\u01B0\u1EE3c b\u1ED5 sung th\xF4ng tin sau khi t\u1EA1o.",
    "captureSettings.autoEnrich.label": "T\u1EF1 \u0111\u1ED9ng b\u1ED5 sung th\xF4ng tin cho c\xF4ng ty \u0111\xE3 thu th\u1EADp",
    "captureSettings.autoEnrich.help": "Khi b\u1EADt, m\u1ED7i c\xF4ng ty m\u1EDBi t\u1EA1o t\u1EEB th\u01B0 \u0111\xE3 thu th\u1EADp s\u1EBD \u0111\u01B0\u1EE3c l\u1EADp h\u1ED3 s\u01A1 web t\u1EF1 \u0111\u1ED9ng \u2014 website c\u1EE7a c\xF4ng ty \u0111\u01B0\u1EE3c \u0111\u1ECDc v\xE0 h\u1ED3 s\u01A1 \u0111\u01B0\u1EE3c \u0111i\u1EC1n. Ch\u1EA1y trong m\u1ED9t gi\u1EDBi h\u1EA1n theo ng\xE0y.",
    "captureSettings.adminOnly": "Ch\u1EC9 qu\u1EA3n tr\u1ECB vi\xEAn ho\u1EB7c v\u1EADn h\xE0nh m\u1EDBi \u0111\u1ED5i \u0111\u01B0\u1EE3c m\u1EE5c n\xE0y.",
    "ownDomains.companyTitle": "T\xEAn mi\u1EC1n t\u1EEB h\u1ED3 s\u01A1 c\xF4ng ty",
    "ownDomains.title": "T\xEAn mi\u1EC1n email c\u1EE7a c\xF4ng ty",
    "ownDomains.sub": "Nh\u1EEFng t\xEAn mi\u1EC1n thu\u1ED9c v\u1EC1 c\xF4ng ty n\xE0y. Khi \u0111\u1ED3ng nghi\u1EC7p vi\u1EBFt th\u01B0 cho nhau, th\u01B0 \u0111\xF3 kh\xF4ng \u0111\u01B0\u1EE3c l\u01B0u. K\u1EC3 c\u1EA3 v\u1EDBi b\u1EA1n.",
    "ownDomains.irreversible": "Th\xEAm m\u1ED9t t\xEAn mi\u1EC1n s\u1EBD c\xF3 hi\u1EC7u l\u1EF1c t\u1EEB th\u01B0 k\u1EBF ti\u1EBFp. N\u1EBFu sau n\xE0y x\xF3a \u0111i, vi\u1EC7c thu th\u1EADp s\u1EBD ti\u1EBFp t\u1EE5c t\u1EEB th\u1EDDi \u0111i\u1EC3m \u0111\xF3. Nh\u1EEFng th\u01B0 \u0111\xE3 b\u1ECB b\u1ECF qua trong th\u1EDDi gian t\xEAn mi\u1EC1n c\xF2n \u0111\u01B0\u1EE3c \u0111\u0103ng k\xFD th\xEC kh\xF4ng th\u1EC3 \u0111\u01B0\u1EE3c g\u1EEDi l\u1EA1i qua b\u1EA5t k\u1EF3 h\u1ED9p th\u01B0 n\xE0o n\u1EEFa. Th\u01B0 \u0111\xE3 thu th\u1EADp th\xEC v\u1EABn c\xF2n.",
    "ownDomains.fromCompany": "T\u1EEB h\u1ED3 s\u01A1 c\xF4ng ty. S\u1EEDa t\u1EA1i \u0111\xF3:",
    "ownDomains.empty": "Ch\u01B0a \u0111\u0103ng k\xFD th\xEAm t\xEAn mi\u1EC1n n\xE0o. H\xE3y th\xEAm n\u1EBFu c\xF4ng ty b\u1EA1n c\xF2n g\u1EEDi th\u01B0 t\u1EEB m\u1ED9t t\xEAn mi\u1EC1n kh\xE1c.",
    "ownDomains.confirmed": "\u0111\xE3 x\xE1c nh\u1EADn",
    "ownDomains.candidate": "th\u1EA5y tr\xEAn m\u1ED9t h\u1ED9p th\u01B0 \u0111\xE3 k\u1EBFt n\u1ED1i, ch\u01B0a x\xE1c nh\u1EADn",
    "ownDomains.add": "Th\xEAm",
    "ownDomains.addLabel": "Th\xEAm t\xEAn mi\u1EC1n c\u1EE7a c\xF4ng ty",
    "ownDomains.placeholder": "vidu.com",
    "ownDomains.remove": "X\xF3a {domain}",
    "webhooks.title": "Webhook",
    "webhooks.sub": "C\xE1c \u0111\u0103ng k\xFD g\u1EEDi ra, nh\u1EADn HTTP POST c\xF3 ch\u1EEF k\xFD cho nh\u1EEFng s\u1EF1 ki\u1EC7n \u0111\u01B0\u1EE3c ch\u1ECDn.",
    "webhooks.new": "\u0110\u0103ng k\xFD m\u1EDBi",
    "webhooks.notConfigured": "Webhook g\u1EEDi ra ch\u01B0a \u0111\u01B0\u1EE3c b\u1EADt tr\xEAn b\u1EA3n tri\u1EC3n khai n\xE0y \u2014 c\u1EA7n c\u1EA5u h\xECnh kho\xE1 k\xFD tr\u01B0\u1EDBc.",
    "webhooks.state.active": "\u0110ang b\u1EADt",
    "webhooks.state.paused": "T\u1EA1m d\u1EEBng",
    "webhooks.updated": "C\u1EADp nh\u1EADt {date}",
    "webhooks.field.targetUrl": "URL \u0111\xEDch",
    "webhooks.field.eventTypes": "Lo\u1EA1i s\u1EF1 ki\u1EC7n",
    "webhooks.field.state": "Tr\u1EA1ng th\xE1i",
    "webhooks.edit": "S\u1EEDa",
    "webhooks.archive": "L\u01B0u tr\u1EEF",
    "webhooks.archiveConfirm": "L\u01B0u tr\u1EEF s\u1EBD d\u1EEBng m\u1ECDi l\u01B0\u1EE3t g\u1EEDi cho \u0111\u0103ng k\xFD n\xE0y. Kh\xF4ng th\u1EC3 ho\xE0n t\xE1c.",
    "webhooks.rotate": "\u0110\u1ED5i kho\xE1 k\xFD",
    "webhooks.rotateConfirm.title": "\u0110\u1ED5i kho\xE1 k\xFD?",
    "webhooks.rotateConfirm.body": "X\xE1c nh\u1EADn s\u1EBD v\xF4 hi\u1EC7u ho\xE1 kho\xE1 hi\u1EC7n t\u1EA1i ngay l\u1EADp t\u1EE9c r\u1ED3i hi\u1EC7n kho\xE1 m\u1EDBi \u0111\xFAng m\u1ED9t l\u1EA7n. H\xE3y sao ch\xE9p v\xE0 c\u1EADp nh\u1EADt cho b\xEAn nh\u1EADn ngay khi \u0111\u1ED5i xong.",
    "webhooks.secret.title": "Kho\xE1 k\xFD",
    "webhooks.secret.warning": "Kho\xE1 n\xE0y ch\u1EC9 hi\u1EC7n m\u1ED9t l\u1EA7n v\xE0 kh\xF4ng l\u1EA5y l\u1EA1i \u0111\u01B0\u1EE3c. H\xE3y l\u01B0u ngay \u2014 m\u1ECDi l\u01B0\u1EE3t g\u1EEDi \u0111\u1EC1u \u0111\u01B0\u1EE3c k\xFD b\u1EB1ng n\xF3.",
    "webhooks.secret.copy": "Sao ch\xE9p",
    "webhooks.secret.copied": "\u0110\xE3 sao ch\xE9p",
    "webhooks.secret.copyFailed": "Kh\xF4ng t\u1EF1 sao ch\xE9p \u0111\u01B0\u1EE3c \u2014 h\xE3y b\xF4i \u0111en r\u1ED3i t\u1EF1 sao ch\xE9p kho\xE1.",
    "webhooks.secret.done": "Xong",
    "webhooks.deliveries.show": "Xem l\u01B0\u1EE3t g\u1EEDi",
    "webhooks.deliveries.hide": "\u1EA8n l\u01B0\u1EE3t g\u1EEDi",
    "webhooks.deliveries.empty": "Ch\u01B0a c\xF3 l\u01B0\u1EE3t g\u1EEDi n\xE0o.",
    "webhooks.deliveries.deadLetterGroup": "\u0110\xE3 b\u1ECF v\xE0o h\xE0ng l\u1ED7i ({count})",
    "webhooks.deliveries.allGroup": "C\xE1c l\u01B0\u1EE3t kh\xE1c",
    "webhooks.deliveries.column.status": "Tr\u1EA1ng th\xE1i",
    "webhooks.deliveries.column.event": "S\u1EF1 ki\u1EC7n",
    "webhooks.deliveries.column.attempts": "S\u1ED1 l\u1EA7n th\u1EED",
    "webhooks.deliveries.column.lastStatusCode": "Tr\u1EA1ng th\xE1i cu\u1ED1i",
    "webhooks.deliveries.column.lastError": "L\u1ED7i cu\u1ED1i",
    "webhooks.deliveries.column.created": "T\u1EA1o l\xFAc",
    "webhooks.deliveries.column.resolved": "K\u1EBFt th\xFAc / l\u1EA7n th\u1EED t\u1EDBi",
    "webhooks.deliveries.status.pending": "\u0110ang ch\u1EDD",
    "webhooks.deliveries.status.delivered": "\u0110\xE3 g\u1EEDi",
    "webhooks.deliveries.status.retrying": "\u0110ang th\u1EED l\u1EA1i",
    "webhooks.deliveries.status.dead_lettered": "\u0110\xE3 b\u1ECF v\xE0o h\xE0ng l\u1ED7i",
    "webhooks.deliveries.replay": "G\u1EEDi l\u1EA1i",
    "webhooks.deliveries.replayConfirm.title": "G\u1EEDi l\u1EA1i l\u01B0\u1EE3t n\xE0y?",
    "webhooks.deliveries.replayConfirm.body": "Th\u1EED g\u1EEDi l\u1EA1i ngay, k\xFD b\u1EB1ng kho\xE1 hi\u1EC7n t\u1EA1i v\xE0 m\u1ED9t d\u1EA5u th\u1EDDi gian m\u1EDBi. N\xF3 kh\xF4ng ch\u1EDD l\u1EA7n th\u1EED theo l\u1ECBch k\u1EBF ti\u1EBFp.",
    "reindexbanner.needed": "C\u1EA7n d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c",
    "reindexbanner.link": "R\xE0 so\xE1t trong c\xE0i \u0111\u1EB7t",
    "embedreindex.title": "Ch\u1EC9 m\u1EE5c t\xECm ki\u1EBFm",
    "embedreindex.sub": "Tr\u1EA1ng th\xE1i d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c c\u1EE7a kho embedding \u2014 ch\u1EC9 qu\u1EA3n tr\u1ECB v\xE0 v\u1EADn h\xE0nh, k\u1EC3 c\u1EA3 vi\u1EC7c xem.",
    "embedreindex.loading": "\u0110ang ki\u1EC3m tra tr\u1EA1ng th\xE1i ch\u1EC9 m\u1EE5c\u2026",
    "embedreindex.statusUnavailable": "Hi\u1EC7n ch\u01B0a xem \u0111\u01B0\u1EE3c tr\u1EA1ng th\xE1i ch\u1EC9 m\u1EE5c.",
    "embedreindex.statusIdle": "\u0110\xE3 c\u1EADp nh\u1EADt",
    "embedreindex.statusNeeded": "C\u1EA7n d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c",
    "embedreindex.statusReembedding": "\u0110ang d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c\u2026",
    "embedreindex.lastProgress": "Ti\u1EBFn tri\u1EC3n g\u1EA7n nh\u1EA5t c\xE1ch \u0111\xE2y {duration}",
    "embedreindex.entitiesPending": "{count} th\u1EF1c th\u1EC3 \u0111ang ch\u1EDD",
    "embedreindex.workspacePending": "{count} \u0111ang ch\u1EDD",
    "embedreindex.reviewCta": "R\xE0 so\xE1t v\xE0 d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c",
    "embedreindex.rebuildCta": "D\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c",
    "embedreindex.confirmTitle": "B\u1EAFt \u0111\u1EA7u d\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c",
    "embedreindex.rebuildTitle": "D\u1EF1ng l\u1EA1i ch\u1EC9 m\u1EE5c t\xECm ki\u1EBFm",
    "embedreindex.confirmCta": "B\u1EAFt \u0111\u1EA7u d\u1EF1ng l\u1EA1i",
    "embedreindex.rebuildConfirmCta": "D\u1EF1ng l\u1EA1i ngay",
    "embedreindex.starting": "\u0110ang b\u1EAFt \u0111\u1EA7u\u2026",
    "embedreindex.previewLoading": "\u0110ang \u01B0\u1EDBc t\xEDnh ph\u1EA1m vi\u2026",
    "embedreindex.estimateEntities": "S\u1ED1 th\u1EF1c th\u1EC3 c\u1EA7n embed l\u1EA1i:",
    "embedreindex.estimateTokens": "S\u1ED1 token AI \u01B0\u1EDBc t\xEDnh:",
    "embedreindex.estimateCost": "Chi ph\xED \u01B0\u1EDBc t\xEDnh:",
    "embedreindex.estimateQualityHeuristic": "\u01AF\u1EDBc t\xEDnh theo kinh nghi\u1EC7m \u2014 m\u1EE9c s\xE0n cho kh\u1ED1i l\u01B0\u1EE3ng khi ch\u01B0a c\xF3 s\u1ED1 li\u1EC7u, kh\xF4ng ph\u1EA3i chi ti\xEAu \u0111\xE3 quan s\xE1t \u0111\u01B0\u1EE3c.",
    "embedreindex.utilizationTitle": "\u1EA2nh h\u01B0\u1EDFng h\u1EA1n m\u1EE9c",
    "embedreindex.impact.normal": "b\xECnh th\u01B0\u1EDDng",
    "embedreindex.impact.degraded": "s\u1EBD chuy\u1EC3n sang ch\u1EBF \u0111\u1ED9 ti\u1EBFt ki\u1EC7m",
    "embedreindex.impact.queued": "s\u1EBD b\u1ECB x\u1EBFp h\xE0ng",
    "consent.title": "Cho ph\xE9p truy c\u1EADp",
    "consent.asks": "{client} mu\u1ED1n h\xE0nh \u0111\u1ED9ng trong Margince v\u1EDBi danh ngh\u0129a c\u1EE7a b\u1EA1n.",
    "consent.redirectsTo": "Margince s\u1EBD g\u1EEDi \u1EE7y quy\u1EC1n tr\u1EDF l\u1EA1i {host}.",
    "consent.redirectsToLoopback": "\u0110\xF3 l\xE0 \u0111\u1ECBa ch\u1EC9 tr\xEAn ch\xEDnh m\xE1y n\xE0y, v\xE0 k\u1EBFt n\u1ED1i n\xE0y kh\xF4ng th\u1EC3 ch\u1EE9ng minh ch\u01B0\u01A1ng tr\xECnh n\xE0o \u0111ang l\u1EAFng nghe \u1EDF \u0111\xF3.",
    "consent.lend": "Cho n\xF3 m\u01B0\u1EE3n m\u1ED9t passport Agent c\u1EE7a b\u1EA1n",
    "consent.grantedNote": "K\u1EBFt n\u1ED1i n\xE0y nh\u1EADn \u0111\xFAng nh\u1EEFng ph\u1EA1m vi hi\u1EC3n th\u1ECB \u1EDF \u0111\xE2y \u2014 \u0111\xFAng nh\u1EEFng g\xEC passport n\xE0y mang.",
    "consent.offline": "N\xF3 s\u1EBD gi\u1EEF k\u1EBFt n\u1ED1i m\xE0 kh\xF4ng h\u1ECFi l\u1EA1i, t\u1EF1 gia h\u1EA1n quy\u1EC1n truy c\u1EADp cho \u0111\u1EBFn khi b\u1EA1n thu h\u1ED3i.",
    "consent.approve": "Cho ph\xE9p",
    "consent.deny": "T\u1EEB ch\u1ED1i truy c\u1EADp",
    "consent.emptyTitle": "B\u1EA1n c\u1EA7n c\xF3 m\u1ED9t passport Agent tr\u01B0\u1EDBc \u0111\xE3",
    "consent.emptyBody": "Passport l\xE0 quy\u1EC1n h\u1EA1n b\u1EA1n cho m\u1ED9t Agent m\u01B0\u1EE3n \u2014 n\xF3 kh\xF4ng bao gi\u1EDD v\u01B0\u1EE3t qu\xE1 quy\u1EC1n c\u1EE7a ch\xEDnh b\u1EA1n, v\xE0 b\u1EA1n thu h\u1ED3i \u0111\u01B0\u1EE3c b\u1EA5t c\u1EE9 l\xFAc n\xE0o. H\xE3y t\u1EA1o m\u1ED9t passport, ch\xFAng t\xF4i s\u1EBD \u0111\u01B0a b\u1EA1n quay l\u1EA1i \u0111\xE2y \u0111\u1EC3 ho\xE0n t\u1EA5t k\u1EBFt n\u1ED1i {client}.",
    "consent.emptyCta": "T\u1EA1o m\u1ED9t passport",
    "consent.expires": "h\u1EBFt h\u1EA1n {date}",
    "consent.resumeTitle": "Ho\xE0n t\u1EA5t k\u1EBFt n\u1ED1i {client}",
    "consent.resumeBody": "B\u1EA1n t\u1EDBi \u0111\xE2y \u0111\u1EC3 t\u1EA1o m\u1ED9t passport cho {client}. C\xF3 r\u1ED3i th\xEC ti\u1EBFp t\u1EE5c t\u1EEB ch\u1ED7 \u0111ang d\u1EDF.",
    "consent.resume": "Ti\u1EBFp t\u1EE5c k\u1EBFt n\u1ED1i",
    "consent.resumeDismiss": "Hu\u1EF7 k\u1EBFt n\u1ED1i n\xE0y",
    "consent.reentering": "\u0110ang k\u1EBFt n\u1ED1i l\u1EA1i\u2026",
    "consent.backToApp": "Quay l\u1EA1i Margince",
    "consent.staleTitle": "Y\xEAu c\u1EA7u n\xE0y \u0111\xE3 h\u1EBFt h\u1EA1n",
    // No {client}: this card renders without the consent-request fetch, so the
    // client's name is not available to name here.
    "consent.staleBody": "Y\xEAu c\u1EA7u k\u1EBFt n\u1ED1i kh\xF4ng c\xF2n hi\u1EC7u l\u1EF1c. H\xE3y quay l\u1EA1i \u1EE9ng d\u1EE5ng b\u1EA1n \u0111ang k\u1EBFt n\u1ED1i v\xE0 b\u1EAFt \u0111\u1EA7u l\u1EA1i \u2014 t\u1EA3i l\u1EA1i trang n\xE0y kh\xF4ng gi\xFAp \u0111\u01B0\u1EE3c g\xEC.",
    "consent.unlendableTitle": "Passport \u0111\xF3 kh\xF4ng cho m\u01B0\u1EE3n \u0111\u01B0\u1EE3c n\u1EEFa",
    "consent.unlendableBody": "Passport b\u1EA1n ch\u1ECDn cho {client} \u0111\xE3 b\u1ECB thu h\u1ED3i, \u0111\xE3 h\u1EBFt h\u1EA1n, ho\u1EB7c \u0111ang g\u1EAFn v\u1EDBi m\u1ED9t k\u1EBFt n\u1ED1i kh\xE1c. H\xE3y ch\u1ECDn passport kh\xE1c b\xEAn d\u01B0\u1EDBi.",
    "consent.invalidTitle": "Kh\xF4ng ho\xE0n t\u1EA5t \u0111\u01B0\u1EE3c y\xEAu c\u1EA7u k\u1EBFt n\u1ED1i n\xE0y",
    "consent.invalidBody": "B\u1EA3n c\xE0i \u0111\u1EB7t n\xE0y s\u1EBD kh\xF4ng cho ph\xE9p y\xEAu c\u1EA7u \u1EDF d\u1EA1ng hi\u1EC7n t\u1EA1i \u2014 c\xF3 th\u1EC3 \u1EE9ng d\u1EE5ng kh\xF4ng c\xF2n \u0111\u01B0\u1EE3c \u0111\u0103ng k\xFD \u1EDF \u0111\xE2y. H\xE3y quay l\u1EA1i \u1EE9ng d\u1EE5ng b\u1EA1n \u0111ang k\u1EBFt n\u1ED1i v\xE0 b\u1EAFt \u0111\u1EA7u l\u1EA1i.",
    "consent.unnamedPassport": "Passport ch\u01B0a \u0111\u1EB7t t\xEAn ({id})",
    "person.thin.title": "Nh\u1EEFng g\xEC \u0111\xE3 bi\u1EBFt \u0111\u1EBFn gi\u1EDD",
    "person.thin.known": "\u0110\xE3 c\xF3 {what} c\u1EE7a {name}, nh\u01B0ng ch\u01B0a ai b\xEAn m\xECnh ghi nh\u1EADn trao \u0111\u1ED5i v\u1EDBi h\u1ECD.",
    "person.thin.remediation.capture": "H\xE3y k\u1EBFt n\u1ED1i h\u1ED9p th\u01B0 v\u1EABn vi\u1EBFt cho h\u1ECD, trang n\xE0y s\u1EBD t\u1EF1 \u0111\u1EA7y l\xEAn \u2014 m\u1ED7i tr\u01B0\u1EDDng k\xE8m ngu\u1ED3n g\u1ED1c c\u1EE7a n\xF3.",
    "person.thin.remediation.employer": "H\xE3y th\xEAm n\u01A1i h\u1ECD l\xE0m vi\u1EC7c, Margince s\u1EBD \u0111\u1ECDc website c\xF4ng ty \u0111\xF3 \u0111\u1EC3 t\xECm vai tr\xF2 c\u1EE7a h\u1ECD.",
    "person.thin.logFirst": "Ghi nh\u1EADn t\u01B0\u01A1ng t\xE1c \u0111\u1EA7u ti\xEAn",
    "person.timeline.all": "T\u1EA5t c\u1EA3",
    "person.timeline.messages": "Tin nh\u1EAFn",
    "person.timeline.meetings": "Cu\u1ED9c h\u1ECDp",
    "person.timeline.tasks": "C\xF4ng vi\u1EC7c",
    "person.enriched.title": "Nh\u1EEFng g\xEC Margince \u0111\u1ECDc \u0111\u01B0\u1EE3c",
    "person.enriched.sub": "M\u1ED7i gi\xE1 tr\u1ECB k\xE8m \u0111o\u1EA1n v\u0103n b\u1EA3n \u0111\xE3 \u0111\u1ECDc ra n\xF3. B\u1EA1n s\u1EEDa m\u1ED9t gi\xE1 tr\u1ECB th\xEC b\u1EA3n s\u1EEDa \u0111\u01B0\u1EE3c gi\u1EEF nguy\xEAn.",
    "person.enriched.field.title": "Ch\u1EE9c danh",
    "person.enriched.field.phone": "\u0110i\u1EC7n tho\u1EA1i",
    "person.enriched.field.role": "Vai tr\xF2",
    "person.enriched.field.linkedin": "LinkedIn",
    "person.enriched.field.org_name": "C\xF4ng ty",
    "person.enriched.readFrom": "\u0110\u1ECDc t\u1EEB {source} v\xE0o {when}",
    "person.enriched.correctedByYou": "B\u1EA1n \u0111\xE3 s\u1EEDa",
    "person.enriched.confirmed": "\u0110\xE3 x\xE1c nh\u1EADn",
    "person.enriched.correct": "S\u1EEDa",
    "person.enriched.confirm": "\u0110\xFAng r\u1ED3i",
    "person.enriched.save": "L\u01B0u b\u1EA3n s\u1EEDa",
    "person.enriched.cancel": "Hu\u1EF7",
    "person.graph.loading": "\u0110ang \u0111\u1ECDc m\u1EA1ng l\u01B0\u1EDBi quanh contact n\xE0y\u2026",
    "person.graph.routeTitle": "\u0110\u01B0\u1EDDng ti\u1EBFp c\u1EADn th\xE2n thi\u1EBFt nh\u1EA5t",
    "person.graph.routeDirect": "{name} \u0111\xE3 c\xF3 trao \u0111\u1ED5i v\u1EDBi h\u1ECD.",
    "person.graph.routeVia": "{name} c\xF3 trao \u0111\u1ED5i v\u1EDBi {through} \u1EDF c\xF9ng c\xF4ng ty.",
    "person.graph.noRoute": "Ch\u01B0a ai b\xEAn m\xECnh trao \u0111\u1ED5i v\u1EDBi h\u1ECD hay v\u1EDBi ai \u1EDF c\xF4ng ty h\u1ECD.",
    "person.graph.direct": "Ai quen h\u1ECD",
    "person.graph.directSub": "Nh\u1EEFng \u0111\u1ED3ng nghi\u1EC7p \u0111\xE3 t\u1EF1 m\xECnh trao \u0111\u1ED5i v\u1EDBi contact n\xE0y.",
    "person.graph.noDirect": "Ch\u01B0a ai b\xEAn m\xECnh trao \u0111\u1ED5i v\u1EDBi h\u1ECD.",
    "person.graph.account": "\u1EDE c\xF9ng c\xF4ng ty",
    "person.graph.accountSub": "\u0110\u1ED3ng nghi\u1EC7p c\u1EE7a h\u1ECD, v\xE0 ai b\xEAn m\xECnh th\xE2n nh\u1EA5t v\u1EDBi t\u1EEBng ng\u01B0\u1EDDi.",
    "person.graph.noAccount": "Kh\xF4ng c\xF3 contact n\xE0o kh\xE1c \u0111\u01B0\u1EE3c ghi nh\u1EADn \u1EDF c\xF4ng ty h\u1ECD.",
    "person.graph.omitted": "M\u1ED9t ph\u1EA7n b\u1ECB \u1EA9n v\xEC b\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n xem.",
    "person.graph.noEdge": "Ch\u01B0a ghi nh\u1EADn trao \u0111\u1ED5i n\xE0o v\u1EDBi {name}.",
    "person.graph.withColleague": "v\u1EDBi {name}",
    "person.graph.withContact": "v\u1EDBi contact n\xE0y",
    "person.graph.counts": "{total} l\u01B0\u1EE3t t\u01B0\u01A1ng t\xE1c trong 90 ng\xE0y \xB7 {inbound} \u0111\u1EBFn, {outbound} \u0111i",
    "person.graph.countsOnly": "Ch\u1EC9 l\xE0 s\u1ED1 \u0111\u1EBFm \u2014 n\u1ED9i dung tin nh\u1EAFn v\u1EABn n\u1EB1m tr\xEAn timeline.",
    "person.graph.untitledMessage": "Tin nh\u1EAFn kh\xF4ng c\xF3 ti\xEAu \u0111\u1EC1",
    "person.graph.dropped": "C\xF2n {count} m\u1EE5c kh\xF4ng hi\u1EC3n th\u1ECB.",
    "person.moment.dismiss": "\u0110\u1EC3 sau",
    "person.moment.recommended": "Ti\u1EBFp theo:",
    "person.moment.willConfirm": "s\u1EBD h\u1ECFi b\u1EA1n x\xE1c nh\u1EADn",
    "person.moment.blocked": "Kh\xF4ng d\xF9ng \u0111\u01B0\u1EE3c tr\xEAn b\u1EA3n ghi n\xE0y.",
    "person.moment.kind.replied_after_gap": "H\u1ECD \u0111\xE3 quay l\u1EA1i",
    "person.moment.kind.unanswered_inbound": "B\u1EA1n c\xF2n n\u1EE3 h\u1ED3i \u0111\xE1p",
    "person.moment.kind.meeting_ahead": "S\u1EAFp t\u1EDBi",
    "person.moment.kind.task_overdue": "Qu\xE1 h\u1EA1n",
    "person.moment.kind.went_quiet": "\u0110\xE3 im \u1EAFng",
    "person.change.repliedAfterGap": "H\u1ECD h\u1ED3i \u0111\xE1p sau {days} ng\xE0y im \u1EAFng.",
    "person.change.wentQuiet": "Kh\xF4ng c\xF3 g\xEC x\u1EA3y ra su\u1ED1t {days} ng\xE0y.",
    "person.change.warmed": "Quan h\u1EC7 \u0111\xE3 chuy\u1EC3n t\u1EEB {from} l\xEAn {to}.",
    "person.change.cooled": "Quan h\u1EC7 \u0111\xE3 t\u1EE5t t\u1EEB {from} xu\u1ED1ng {to}.",
    "person.band.none": "ch\u01B0a li\xEAn h\u1EC7",
    "person.band.weak": "y\u1EBFu",
    "person.band.moderate": "v\u1EEBa",
    "person.band.strong": "m\u1EA1nh",
    "person.pulse.title": "Quan h\u1EC7",
    "person.pulse.warmestIs": "{name} c\xF3 quan h\u1EC7 th\xE2n thi\u1EBFt nh\u1EA5t b\xEAn m\xECnh.",
    "person.pulse.nobodyYet": "Ch\u01B0a ai b\xEAn m\xECnh ghi nh\u1EADn trao \u0111\u1ED5i v\u1EDBi h\u1ECD.",
    "person.pulse.lastInbound": "H\u1ECD vi\u1EBFt l\u1EA7n cu\u1ED1i",
    "person.pulse.lastOutbound": "M\xECnh vi\u1EBFt l\u1EA7n cu\u1ED1i",
    "person.pulse.neverInbound": "ch\u01B0a bao gi\u1EDD",
    "person.pulse.neverOutbound": "ch\u01B0a bao gi\u1EDD",
    "person.pulse.why": "C\xE1ch t\xEDnh con s\u1ED1 n\xE0y",
    "person.pulse.arithmetic": "\u0110i\u1EC3m {score}/100 = 100 x \u0111\u1ED9 g\u1EA7n \u0111\xE2y {recency} x t\u1EA7n su\u1EA5t {frequency} x m\u1EE9c qua l\u1EA1i {reciprocity}. T\xEDnh l\xFAc \u0111\u1ECDc t\u1EEB nh\u1ECBp trao \u0111\u1ED5i \u0111\xE3 thu th\u1EADp, kh\xF4ng bao gi\u1EDD l\u01B0u l\u1EA1i.",
    "person.identity.title": "Danh t\xEDnh",
    "person.identity.email": "Email",
    "person.identity.phone": "\u0110i\u1EC7n tho\u1EA1i",
    "person.identity.currentRole": "Vai tr\xF2 hi\u1EC7n t\u1EA1i",
    "person.identity.buyingRole": "Vai tr\xF2 mua h\xE0ng",
    "person.career.title": "Vai tr\xF2 tr\u01B0\u1EDBc \u0111\xE2y",
    "person.consent.title": "Ch\u1ED1t ki\u1EC3m g\u1EEDi ra",
    "person.consent.allowed": "\u0110\u01B0\u1EE3c ph\xE9p: {purposes}",
    "person.consent.noneGranted": "Ch\u01B0a m\u1EE5c \u0111\xEDch n\xE0o \u0111\u01B0\u1EE3c c\u1EA5p ph\xE9p, n\xEAn vi\u1EC7c g\u1EEDi ra v\u1EABn b\u1ECB ch\u1EB7n.",
    "person.consent.blocked": "B\u1ECB ch\u1EB7n: {purposes}",
    "person.network.title": "Ai b\xEAn m\xECnh quen h\u1ECD",
    "person.network.twoWay": "{count} l\u01B0\u1EE3t trao \u0111\u1ED5i hai chi\u1EC1u trong 90 ng\xE0y",
    "person.network.oneSided": "{count} l\u01B0\u1EE3t t\u01B0\u01A1ng t\xE1c trong 90 ng\xE0y, m\u1ED9t chi\u1EC1u",
    "person.network.replied": "\u0111\xE3 h\u1ED3i \u0111\xE1p {when}",
    "person.page.loading": "\u0110ang t\u1EA3i\u2026",
    "person.page.notOpened": "Kh\xF4ng m\u1EDF \u0111\u01B0\u1EE3c li\xEAn h\u1EC7 n\xE0y.",
    "person.page.asideLabel": "B\u1ED1i c\u1EA3nh quan h\u1EC7",
    "person.page.buyingRole": "Vai tr\xF2 mua h\xE0ng",
    "person.page.owner": "Ng\u01B0\u1EDDi ph\u1EE5 tr\xE1ch",
    "person.page.ownerAssigned": "\u0110\xE3 giao",
    "person.page.ownerUnassigned": "Ch\u01B0a giao",
    "person.page.linkedin": "LinkedIn",
    "person.page.tabPlaceholder": "Th\u1EBB n\xE0y ch\u01B0a \u0111\u01B0\u1EE3c x\xE2y d\u1EF1ng. Trang t\u1ED5ng quan gi\u1EEF ph\u1EA7n quan h\u1EC7; th\u1EBB n\xE0y s\u1EBD gi\u1EEF {topic}.",
    "person.tab.overview": "T\u1ED5ng quan",
    "person.tab.activity": "Ho\u1EA1t \u0111\u1ED9ng",
    "person.tab.deals": "Deals",
    "person.tab.meetings": "Cu\u1ED9c h\u1ECDp",
    "person.tab.research": "Nghi\xEAn c\u1EE9u",
    "person.tab.files": "T\u1EC7p",
    "person.tab.history": "L\u1ECBch s\u1EED",
    "person.topic.overview": "ph\u1EA7n t\u1ED5ng quan",
    "person.topic.activity": "ph\u1EA7n ho\u1EA1t \u0111\u1ED9ng",
    "person.topic.deals": "c\xE1c deal",
    "person.topic.meetings": "c\xE1c cu\u1ED9c h\u1ECDp",
    "person.topic.research": "ph\u1EA7n nghi\xEAn c\u1EE9u",
    "person.topic.files": "c\xE1c t\u1EC7p",
    "person.topic.history": "ph\u1EA7n l\u1ECBch s\u1EED",
    "person.action.email": "Email",
    "person.action.call": "G\u1ECDi",
    "person.action.book": "\u0110\u1EB7t l\u1ECBch",
    "person.action.addTask": "Th\xEAm vi\u1EC7c",
    "person.action.research": "Nghi\xEAn c\u1EE9u",
    "person.action.more": "Thao t\xE1c kh\xE1c",
    "person.strip.lastInbound": "Nh\u1EADn g\u1EA7n nh\u1EA5t",
    "person.strip.lastOutbound": "G\u1EEDi g\u1EA7n nh\u1EA5t",
    "person.strip.reciprocity": "M\u1EE9c qua l\u1EA1i",
    "person.strip.openDeal": "Deal \u0111ang m\u1EDF",
    "person.strip.nextMeeting": "Cu\u1ED9c h\u1ECDp k\u1EBF ti\u1EBFp",
    "person.strip.consent": "\u0110\u1ED3ng \xFD",
    "person.strip.notShown": "Kh\xF4ng hi\u1EC3n th\u1ECB",
    "person.strip.never": "Ch\u01B0a bao gi\u1EDD",
    "person.strip.today": "H\xF4m nay",
    "person.strip.yesterday": "H\xF4m qua",
    "person.strip.days": "{count} ng\xE0y tr\u01B0\u1EDBc",
    "person.strip.inOut": "{inbound} v\xE0o \xB7 {outbound} ra",
    "person.strip.noOpenDeal": "Kh\xF4ng c\xF3 deal \u0111ang m\u1EDF",
    "person.strip.noMeeting": "Kh\xF4ng c\xF3",
    "person.consent.allowedWord": "\u0110\u01B0\u1EE3c ph\xE9p",
    "person.consent.blockedWord": "B\u1ECB ch\u1EB7n",
    "person.consent.unknownWord": "Ch\u01B0a r\xF5",
    "person.today.heading": "H\xF4m nay v\u1EDBi {name}",
    "person.today.source": "{count} ngu\u1ED3n",
    "person.today.sources": "{count} ngu\u1ED3n",
    "person.today.updated": "C\u1EADp nh\u1EADt {when}",
    "person.today.freshToday": "h\xF4m nay",
    "person.today.freshYesterday": "h\xF4m qua",
    "person.today.freshDaysAgo": "{count} ng\xE0y tr\u01B0\u1EDBc",
    "person.brief.title": "T\xF3m t\u1EAFt quan h\u1EC7",
    "person.brief.reading": "\u0110ang \u0111\u1ECDc m\u1ED1i quan h\u1EC7\u2026",
    "person.brief.empty": "Ch\u01B0a c\xF3 g\xEC \u0111\u01B0\u1EE3c ghi nh\u1EADn \u0111\u1EC3 vi\u1EBFt b\u1EA3n t\xF3m t\u1EAFt n\xE0y t\u1EEB \u0111\xF3.",
    "person.brief.sourceEmail": "Chu\u1ED7i email",
    "person.brief.sourceDeal": "Ghi ch\xFA deal",
    "person.matters.title": "\u0110i\u1EC1u {name} quan t\xE2m",
    "person.matters.priorities": "\u01AFu ti\xEAn",
    "person.matters.objections": "Ph\u1EA3n \u0111\u1ED1i",
    "person.matters.successCriteria": "Ti\xEAu ch\xED th\xE0nh c\xF4ng",
    "person.matters.absent": "Ch\u01B0a ghi nh\u1EADn \u0111i\u1EC1u g\xEC",
    "person.commercial.title": "Deal \u0111ang m\u1EDF & vai tr\xF2 mua h\xE0ng",
    "person.commercial.withheld": "B\u1EA1n kh\xF4ng c\xF3 quy\u1EC1n xem c\xE1c deal c\u1EE7a ng\u01B0\u1EDDi n\xE0y.",
    "person.commercial.noDeal": "Kh\xF4ng c\xF3 deal \u0111ang m\u1EDF.",
    "person.commercial.closes": "ch\u1ED1t {date}",
    "person.commercial.committee": "H\u1ED9i \u0111\u1ED3ng mua h\xE0ng",
    "person.commercial.openDeal": "M\u1EDF deal",
    "person.loops.title": "Cam k\u1EBFt & vi\u1EC7c c\xF2n d\u1EDF",
    "person.loops.empty": "Trong c\xE1c cu\u1ED9c tr\xF2 chuy\u1EC7n \u0111\xE3 ghi nh\u1EADn, kh\xF4ng c\xF3 cam k\u1EBFt hay c\xE2u h\u1ECFi n\xE0o.",
    "person.loops.ours": "B\u1EA1n",
    "person.loops.question": "C\xE2u h\u1ECFi m\u1EDF",
    "person.loops.overdue": "qu\xE1 h\u1EA1n {count} ng\xE0y",
    "person.loops.due": "\u0111\u1EBFn h\u1EA1n {when}",
    "person.loops.dueToday": "h\xF4m nay",
    "person.loops.dueTomorrow": "ng\xE0y mai",
    "person.loops.dueInDays": "trong {count} ng\xE0y",
    "person.loops.waiting": "\u0111ang ch\u1EDD",
    "person.loops.open": "\u0111ang m\u1EDF",
    "person.memory.title": "K\xFD \u1EE9c tr\xF2 chuy\u1EC7n",
    "person.memory.empty": "Ch\u01B0a ghi nh\u1EADn g\xEC tr\xEAn k\xEAnh n\xE0y.",
    "person.memory.all": "T\u1EA5t c\u1EA3",
    "person.memory.email": "Email",
    "person.memory.meetings": "Cu\u1ED9c h\u1ECDp",
    "person.memory.calls": "Cu\u1ED9c g\u1ECDi",
    "person.memory.notes": "Ghi ch\xFA",
    "person.memory.channelEmail": "Email",
    "person.memory.channelMeeting": "Cu\u1ED9c h\u1ECDp",
    "person.memory.channelCall": "Cu\u1ED9c g\u1ECDi",
    "person.memory.channelNote": "Ghi ch\xFA",
    "person.memory.replied": "\u0110\xE3 h\u1ED3i \u0111\xE1p",
    "person.memory.unanswered": "Ch\u01B0a h\u1ED3i \u0111\xE1p",
    "person.rail.nextActions": "Vi\u1EC7c n\xEAn l\xE0m ti\u1EBFp",
    "person.rail.reviewFirst": "Xem l\u1EA1i tr\u01B0\u1EDBc",
    "person.rail.blocked": "B\u1ECB ch\u1EB7n",
    "person.rail.ready": "S\u1EB5n s\xE0ng",
    "person.rail.pulseTitle": "Nh\u1ECBp quan h\u1EC7",
    "person.rail.explain": "Gi\u1EA3i th\xEDch",
    "person.rail.direction": "Chi\u1EC1u",
    "person.rail.twoWay": "Hai chi\u1EC1u",
    "person.rail.oneSided": "M\u1ED9t chi\u1EC1u",
    "person.rail.lastReply": "H\u1ED3i \u0111\xE1p g\u1EA7n nh\u1EA5t",
    "person.rail.coverage": "\u0110\u1ED9 ph\u1EE7",
    "person.rail.colleagueOne": "1 \u0111\u1ED3ng nghi\u1EC7p",
    "person.rail.colleagues": "{count} \u0111\u1ED3ng nghi\u1EC7p",
    "person.rail.trend": "Xu h\u01B0\u1EDBng",
    "person.rail.noInbound": "Kh\xF4ng c\xF3 th\u01B0 \u0111\u1EBFn",
    "person.rail.cooling": "\u0110ang ngu\u1ED9i",
    "person.rail.warming": "\u0110ang \u1EA5m l\xEAn",
    "person.rail.overall": "T\u1ED5ng th\u1EC3",
    "person.rail.thin": "M\u1ECFng",
    "person.rail.atRisk": "C\xF3 r\u1EE7i ro",
    "person.rail.strong": "V\u1EEFng",
    "person.rail.whoKnows": "Ai quen {name}",
    "person.rail.nobodyYet": "\u1EDE \u0111\xE2y ch\u01B0a ai t\u1EEBng trao \u0111\u1ED5i v\u1EDBi h\u1ECD.",
    "person.rail.exchanges": "{count} l\u01B0\u1EE3t trao \u0111\u1ED5i",
    "person.rail.signals": "T\xEDn hi\u1EC7u & r\u1EE7i ro",
    "person.rail.noSignals": "Kh\xF4ng c\xF3 g\xEC n\u1ED5i b\u1EADt \u1EDF m\u1ED1i quan h\u1EC7 n\xE0y.",
    "person.rail.noReplyDays": "Kh\xF4ng h\u1ED3i \u0111\xE1p su\u1ED1t {count} ng\xE0y",
    "person.rail.repliedDaysAgo": "\u0110\xE3 h\u1ED3i \u0111\xE1p {count} ng\xE0y tr\u01B0\u1EDBc",
    "person.rail.singleThreaded": "Ch\u1EC9 m\u1ED9t \u0111\u1EA7u m\u1ED1i trong deal n\xE0y",
    "person.rail.noMeetingBooked": "Ch\u01B0a \u0111\u1EB7t cu\u1ED9c h\u1ECDp k\u1EBF ti\u1EBFp",
    "person.rail.consentTitle": "\u0110\u1ED3ng \xFD & k\xEAnh li\xEAn l\u1EA1c",
    "person.rail.email": "Email",
    "person.rail.phone": "\u0110i\u1EC7n tho\u1EA1i",
    "person.rail.recentActivity": "Ho\u1EA1t \u0111\u1ED9ng g\u1EA7n \u0111\xE2y",
    "person.rail.nothingCaptured": "Ch\u01B0a ghi nh\u1EADn g\xEC.",
    "person.rail.viewAllActivity": "Xem t\u1EA5t c\u1EA3 ho\u1EA1t \u0111\u1ED9ng",
    "person.drawer.close": "\u0110\xF3ng",
    "person.composer.title": "So\u1EA1n th\u01B0 ti\u1EBFp theo \xB7 {name}",
    "person.composer.to": "\u0110\u1EBFn",
    "person.composer.subject": "Ch\u1EE7 \u0111\u1EC1",
    "person.composer.body": "N\u1ED9i dung",
    "person.composer.drafting": "\u0110ang so\u1EA1n b\u1EA3n nh\xE1p\u2026",
    "person.composer.why": "V\xEC sao c\xF3 b\u1EA3n nh\xE1p n\xE0y",
    "person.composer.consentUnknown": "Ch\u01B0a c\xF3 quy\u1EBFt \u0111\u1ECBnh v\u1EC1 s\u1EF1 \u0111\u1ED3ng \xFD cho k\xEAnh n\xE0y.",
    "person.composer.confirmFirst": "Vi\u1EC7c g\u1EEDi c\u1EA7n x\xE1c nh\u1EADn tr\u01B0\u1EDBc. B\u1EA3n nh\xE1p n\xE0y ch\u1EC9 \u0111\u01B0\u1EE3c g\u1EEDi sau khi b\u1EA1n duy\u1EC7t.",
    "person.composer.reviewSend": "Xem l\u1EA1i & g\u1EEDi",
    "person.composer.staged": "\u0110\xE3 \u0111\u01B0a v\xE0o ch\u1EDD duy\u1EC7t",
    "person.composer.aiDisclosure": "B\u1EA3n nh\xE1p c\xF3 h\u1ED7 tr\u1EE3 AI \xB7 h\xE3y \u0111\u1ECDc k\u1EF9 t\u1EEBng t\u1EEB",
    "person.research.title": "Nghi\xEAn c\u1EE9u s\xE2u \xB7 {name}",
    "person.research.publicOnly": "Ch\u1EC9 ngu\u1ED3n c\xF4ng khai",
    "person.research.running": "\u0110ang \u0111\u1ECDc c\xE1c ngu\u1ED3n c\xF4ng khai\u2026",
    "person.research.notConnected": "Ch\u01B0a k\u1EBFt n\u1ED1i nh\xE0 cung c\u1EA5p d\u1EEF li\u1EC7u. Margince kh\xF4ng bao gi\u1EDD t\u1EF1 \xFD nghi\xEAn c\u1EE9u v\u1EC1 m\u1ED9t c\xE1 nh\xE2n \u2014 vi\u1EC7c n\xE0y c\u1EA7n m\u1ED9t nh\xE0 cung c\u1EA5p \u0111\u01B0\u1EE3c c\u1EA5p ph\xE9p.",
    "person.research.staged": "K\u1EBFt qu\u1EA3 \u0111ang \u1EDF tr\u1EA1ng th\xE1i ch\u1EDD. H\u1ED3 s\u01A1 c\u1EE7a {name} kh\xF4ng thay \u0111\u1ED5i cho \u0111\u1EBFn khi b\u1EA1n xem l\u1EA1i v\xE0 l\u01B0u.",
    "person.research.stats": "\u0110\xE3 \u0111\u1ECDc {sources} ngu\u1ED3n \xB7 {claims} nh\u1EADn \u0111\u1ECBnh c\xF3 tr\xEDch d\u1EABn",
    "person.research.dismiss": "B\u1ECF qua",
    "person.research.discard": "H\u1EE7y b\u1ECF",
    "person.research.save": "Xem l\u1EA1i & l\u01B0u {count} nh\u1EADn \u0111\u1ECBnh",
    "person.research.evidenceOrOmit": "C\xF3 h\u1ED7 tr\u1EE3 AI \xB7 c\xF3 b\u1EB1ng ch\u1EE9ng ho\u1EB7c b\u1ECF qua \xB7 ch\u1EC9 th\xF4ng tin c\xF4ng khai",
    "person.meeting.title": "T\xF3m t\u1EAFt cu\u1ED9c h\u1ECDp",
    "person.meeting.loading": "\u0110ang t\u1ED5ng h\u1EE3p b\u1EA3n t\xF3m t\u1EAFt\u2026",
    "person.meeting.assembledNow": "V\u1EEBa \u0111\u01B0\u1EE3c t\u1ED5ng h\u1EE3p t\u1EEB d\u1EEF li\u1EC7u m\u1EDBi nh\u1EA5t",
    "person.meeting.header": "T\u1ED5ng quan",
    "person.meeting.goal": "M\u1EE5c ti\xEAu cu\u1ED9c h\u1ECDp",
    "person.meeting.attendees": "Ng\u01B0\u1EDDi tham d\u1EF1",
    "person.meeting.commitments": "Cam k\u1EBFt c\xF2n m\u1EDF",
    "person.meeting.deal_state": "T\xECnh tr\u1EA1ng th\u01B0\u01A1ng v\u1EE5",
    "person.meeting.risks": "R\u1EE7i ro v\xE0 \u0111i\u1EC3m c\u1EA7n l\u01B0u \xFD",
    "person.meeting.talking_points": "G\u1EE3i \xFD n\u1ED9i dung trao \u0111\u1ED5i",
    "person.meeting.company_context": "B\u1ED1i c\u1EA3nh c\xF4ng ty",
    "co.strip.healthSummary": "T\xECnh h\xECnh",
    "co.strip.healthSummary.failingOf": "{failing}/{rated} \u0111ang g\u1EB7p r\u1EE7i ro",
    "co.strip.healthSummary.of": "{rated}/3 \u0111\xE3 \u0111\u01B0\u1EE3c \u0111\xE1nh gi\xE1",
    "today.source.suggestions": "c\xE1c \u0111\u1EC1 xu\u1EA5t"
  };

  // frontend/src/i18n/index.tsx
  var catalogs = { en, de, vi };
  var unitCopy = extensionCopy;
  var LOCALES = ["en", "de", "vi"];
  var DEFAULT_LOCALE = "en";
  function isLocale(value) {
    return LOCALES.some((locale) => locale === value);
  }
  function detectLocale(languages = globalThis.navigator?.languages ?? (globalThis.navigator?.language ? [globalThis.navigator.language] : [])) {
    for (const tag of languages) {
      const base = tag.toLowerCase().split("-")[0];
      if (isLocale(base)) {
        return base;
      }
    }
    return DEFAULT_LOCALE;
  }
  function translate(locale, key, params) {
    const message = catalogs[locale][key] ?? unitCopy[locale]?.[key] ?? key;
    if (!params) {
      return message;
    }
    return message.replace(
      /\{(\w+)\}/g,
      (whole, name) => name in params ? String(params[name]) : whole
    );
  }
  var LocaleContext = (0, import_react.createContext)({
    locale: DEFAULT_LOCALE,
    setLocale: () => {
    }
  });
  function LocaleProvider({
    initial,
    children
  }) {
    const [locale, setLocale] = (0, import_react.useState)(() => initial ?? detectLocale());
    (0, import_react.useEffect)(() => {
      document.documentElement.lang = locale;
    }, [locale]);
    const value = (0, import_react.useMemo)(() => ({ locale, setLocale }), [locale]);
    return /* @__PURE__ */ React.createElement(LocaleContext.Provider, { value }, children);
  }
  function useLocale() {
    return (0, import_react.useContext)(LocaleContext);
  }
  function useT() {
    const { locale } = (0, import_react.useContext)(LocaleContext);
    return (key, params) => translate(locale, key, params);
  }

  // frontend/src/design-system/atoms.tsx
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/lucide-react.mjs
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/createLucideIcon.mjs
  init_define_import_meta_env();
  var import_react4 = __toESM(require_react_shim(), 1);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/mergeClasses.mjs
  init_define_import_meta_env();
  var mergeClasses = (...classes) => classes.filter((className, index, array) => {
    return Boolean(className) && className.trim() !== "" && array.indexOf(className) === index;
  }).join(" ").trim();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toKebabCase.mjs
  init_define_import_meta_env();
  var toKebabCase = (string) => string.replace(/([a-z0-9])([A-Z])/g, "$1-$2").toLowerCase();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toCamelCase.mjs
  init_define_import_meta_env();
  var toCamelCase = (string) => string.replace(
    /^([A-Z])|[\s-_]+(\w)/g,
    (match, p1, p2) => p2 ? p2.toUpperCase() : p1.toLowerCase()
  );

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs
  var toPascalCase = (string) => {
    const camelCase = toCamelCase(string);
    return camelCase.charAt(0).toUpperCase() + camelCase.slice(1);
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/Icon.mjs
  init_define_import_meta_env();
  var import_react3 = __toESM(require_react_shim(), 1);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/defaultAttributes.mjs
  init_define_import_meta_env();
  var defaultAttributes = {
    xmlns: "http://www.w3.org/2000/svg",
    width: 24,
    height: 24,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 2,
    strokeLinecap: "round",
    strokeLinejoin: "round"
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/hasA11yProp.mjs
  init_define_import_meta_env();
  var hasA11yProp = (props) => {
    for (const prop in props) {
      if (prop.startsWith("aria-") || prop === "role" || prop === "title") {
        return true;
      }
    }
    return false;
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/context.mjs
  init_define_import_meta_env();
  var import_react2 = __toESM(require_react_shim(), 1);
  var LucideContext = (0, import_react2.createContext)({});
  var useLucideContext = () => (0, import_react2.useContext)(LucideContext);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/Icon.mjs
  var Icon = (0, import_react3.forwardRef)(
    ({ color, size, strokeWidth, absoluteStrokeWidth, className = "", children, iconNode, ...rest }, ref) => {
      const {
        size: contextSize = 24,
        strokeWidth: contextStrokeWidth = 2,
        absoluteStrokeWidth: contextAbsoluteStrokeWidth = false,
        color: contextColor = "currentColor",
        className: contextClass = ""
      } = useLucideContext() ?? {};
      const calculatedStrokeWidth = absoluteStrokeWidth ?? contextAbsoluteStrokeWidth ? Number(strokeWidth ?? contextStrokeWidth) * 24 / Number(size ?? contextSize) : strokeWidth ?? contextStrokeWidth;
      return (0, import_react3.createElement)(
        "svg",
        {
          ref,
          ...defaultAttributes,
          width: size ?? contextSize ?? defaultAttributes.width,
          height: size ?? contextSize ?? defaultAttributes.height,
          stroke: color ?? contextColor,
          strokeWidth: calculatedStrokeWidth,
          className: mergeClasses("lucide", contextClass, className),
          ...!children && !hasA11yProp(rest) && { "aria-hidden": "true" },
          ...rest
        },
        [
          ...iconNode.map(([tag, attrs]) => (0, import_react3.createElement)(tag, attrs)),
          ...Array.isArray(children) ? children : [children]
        ]
      );
    }
  );

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/createLucideIcon.mjs
  var createLucideIcon = (iconName, iconNode) => {
    const Component = (0, import_react4.forwardRef)(
      ({ className, ...props }, ref) => (0, import_react4.createElement)(Icon, {
        ref,
        iconNode,
        className: mergeClasses(
          `lucide-${toKebabCase(toPascalCase(iconName))}`,
          `lucide-${iconName}`,
          className
        ),
        ...props
      })
    );
    Component.displayName = toPascalCase(iconName);
    return Component;
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/arrow-right.mjs
  init_define_import_meta_env();
  var __iconNode = [
    ["path", { d: "M5 12h14", key: "1ays0h" }],
    ["path", { d: "m12 5 7 7-7 7", key: "xquz4c" }]
  ];
  var ArrowRight = createLucideIcon("arrow-right", __iconNode);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/calendar-clock.mjs
  init_define_import_meta_env();
  var __iconNode2 = [
    ["path", { d: "M16 14v2.2l1.6 1", key: "fo4ql5" }],
    ["path", { d: "M16 2v3", key: "otl347" }],
    ["path", { d: "M21 7.338V5a2 2 0 00-2-2H5a2 2 0 00-2 2v14a2 2 0 002 2h2.338", key: "7hb8p4" }],
    ["path", { d: "M3 9h5.859", key: "numkqi" }],
    ["path", { d: "M8 2v3", key: "1ioesn" }],
    ["circle", { cx: "16", cy: "16", r: "6", key: "qoo3c4" }]
  ];
  var CalendarClock = createLucideIcon("calendar-clock", __iconNode2);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/check.mjs
  init_define_import_meta_env();
  var __iconNode3 = [["path", { d: "M20 6 9 17l-5-5", key: "1gmf2c" }]];
  var Check = createLucideIcon("check", __iconNode3);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/chevron-down.mjs
  init_define_import_meta_env();
  var __iconNode4 = [["path", { d: "m6 9 6 6 6-6", key: "qrunsl" }]];
  var ChevronDown = createLucideIcon("chevron-down", __iconNode4);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/chevron-right.mjs
  init_define_import_meta_env();
  var __iconNode5 = [["path", { d: "m9 18 6-6-6-6", key: "mthhwq" }]];
  var ChevronRight = createLucideIcon("chevron-right", __iconNode5);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/columns-3.mjs
  init_define_import_meta_env();
  var __iconNode6 = [
    ["rect", { width: "18", height: "18", x: "3", y: "3", rx: "2", key: "afitv7" }],
    ["path", { d: "M9 3v18", key: "fh3hqa" }],
    ["path", { d: "M15 3v18", key: "14nvp0" }]
  ];
  var Columns3 = createLucideIcon("columns-3", __iconNode6);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/ellipsis-vertical.mjs
  init_define_import_meta_env();
  var __iconNode7 = [
    ["circle", { cx: "12", cy: "12", r: "1", key: "41hilf" }],
    ["circle", { cx: "12", cy: "5", r: "1", key: "gxeob9" }],
    ["circle", { cx: "12", cy: "19", r: "1", key: "lyex9k" }]
  ];
  var EllipsisVertical = createLucideIcon("ellipsis-vertical", __iconNode7);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/ellipsis.mjs
  init_define_import_meta_env();
  var __iconNode8 = [
    ["circle", { cx: "12", cy: "12", r: "1", key: "41hilf" }],
    ["circle", { cx: "19", cy: "12", r: "1", key: "1wjl8i" }],
    ["circle", { cx: "5", cy: "12", r: "1", key: "1pcz8c" }]
  ];
  var Ellipsis = createLucideIcon("ellipsis", __iconNode8);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/funnel.mjs
  init_define_import_meta_env();
  var __iconNode9 = [
    [
      "path",
      {
        d: "M10 20a1 1 0 0 0 .553.895l2 1A1 1 0 0 0 14 21v-7a2 2 0 0 1 .517-1.341L21.74 4.67A1 1 0 0 0 21 3H3a1 1 0 0 0-.742 1.67l7.225 7.989A2 2 0 0 1 10 14z",
        key: "sc7q7i"
      }
    ]
  ];
  var Funnel = createLucideIcon("funnel", __iconNode9);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/info.mjs
  init_define_import_meta_env();
  var __iconNode10 = [
    ["circle", { cx: "12", cy: "12", r: "10", key: "1mglay" }],
    ["path", { d: "M12 16v-4", key: "1dtifu" }],
    ["path", { d: "M12 8h.01", key: "e9boi3" }]
  ];
  var Info = createLucideIcon("info", __iconNode10);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/key-round.mjs
  init_define_import_meta_env();
  var __iconNode11 = [
    [
      "path",
      {
        d: "M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z",
        key: "1s6t7t"
      }
    ],
    ["circle", { cx: "16.5", cy: "7.5", r: ".5", fill: "currentColor", key: "w0ekpg" }]
  ];
  var KeyRound = createLucideIcon("key-round", __iconNode11);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/mail.mjs
  init_define_import_meta_env();
  var __iconNode12 = [
    ["path", { d: "m22 7-8.991 5.727a2 2 0 0 1-2.009 0L2 7", key: "132q7q" }],
    ["rect", { x: "2", y: "4", width: "20", height: "16", rx: "2", key: "izxlao" }]
  ];
  var Mail = createLucideIcon("mail", __iconNode12);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/message-circle.mjs
  init_define_import_meta_env();
  var __iconNode13 = [
    [
      "path",
      {
        d: "M2.992 16.342a2 2 0 0 1 .094 1.167l-1.065 3.29a1 1 0 0 0 1.236 1.168l3.413-.998a2 2 0 0 1 1.099.092 10 10 0 1 0-4.777-4.719",
        key: "1sd12s"
      }
    ]
  ];
  var MessageCircle = createLucideIcon("message-circle", __iconNode13);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/pencil-line.mjs
  init_define_import_meta_env();
  var __iconNode14 = [
    ["path", { d: "M13 21h8", key: "1jsn5i" }],
    ["path", { d: "m15 5 4 4", key: "1mk7zo" }],
    [
      "path",
      {
        d: "M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z",
        key: "1a8usu"
      }
    ]
  ];
  var PencilLine = createLucideIcon("pencil-line", __iconNode14);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/phone.mjs
  init_define_import_meta_env();
  var __iconNode15 = [
    [
      "path",
      {
        d: "M13.832 16.568a1 1 0 0 0 1.213-.303l.355-.465A2 2 0 0 1 17 15h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2A18 18 0 0 1 2 4a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-.8 1.6l-.468.351a1 1 0 0 0-.292 1.233 14 14 0 0 0 6.392 6.384",
        key: "9njp5v"
      }
    ]
  ];
  var Phone = createLucideIcon("phone", __iconNode15);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/plus.mjs
  init_define_import_meta_env();
  var __iconNode16 = [
    ["path", { d: "M5 12h14", key: "1ays0h" }],
    ["path", { d: "M12 5v14", key: "s699le" }]
  ];
  var Plus = createLucideIcon("plus", __iconNode16);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/rows-3.mjs
  init_define_import_meta_env();
  var __iconNode17 = [
    ["rect", { width: "18", height: "18", x: "3", y: "3", rx: "2", key: "afitv7" }],
    ["path", { d: "M21 9H3", key: "1338ky" }],
    ["path", { d: "M21 15H3", key: "9uk58r" }]
  ];
  var Rows3 = createLucideIcon("rows-3", __iconNode17);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/search.mjs
  init_define_import_meta_env();
  var __iconNode18 = [
    ["path", { d: "m21 21-4.34-4.34", key: "14j7rj" }],
    ["circle", { cx: "11", cy: "11", r: "8", key: "4ej97u" }]
  ];
  var Search = createLucideIcon("search", __iconNode18);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/send.mjs
  init_define_import_meta_env();
  var __iconNode19 = [
    [
      "path",
      {
        d: "M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11z",
        key: "1ffxy3"
      }
    ],
    ["path", { d: "m21.854 2.147-10.94 10.939", key: "12cjpa" }]
  ];
  var Send = createLucideIcon("send", __iconNode19);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/square-check-big.mjs
  init_define_import_meta_env();
  var __iconNode20 = [
    [
      "path",
      { d: "M21 10.656V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h12.344", key: "2acyp4" }
    ],
    ["path", { d: "m9 11 3 3L22 4", key: "1pflzl" }]
  ];
  var SquareCheckBig = createLucideIcon("square-check-big", __iconNode20);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/sticky-note.mjs
  init_define_import_meta_env();
  var __iconNode21 = [
    [
      "path",
      {
        d: "M21 9a2.4 2.4 0 0 0-.706-1.706l-3.588-3.588A2.4 2.4 0 0 0 15 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2z",
        key: "1dfntj"
      }
    ],
    ["path", { d: "M15 3v5a1 1 0 0 0 1 1h5", key: "6s6qgf" }]
  ];
  var StickyNote = createLucideIcon("sticky-note", __iconNode21);

  // frontend/src/design-system/atoms.tsx
  var import_react5 = __toESM(require_react_shim(), 1);
  var import_react_dom = __toESM(require_react_dom_shim(), 1);
  function Button({
    variant = "ghost",
    small,
    className,
    ...rest
  }) {
    const classes = [
      "btn",
      `btn-${variant}`,
      small ? "btn-sm" : "",
      className ?? ""
    ].filter(Boolean).join(" ");
    return /* @__PURE__ */ React.createElement("button", { type: "button", className: classes, ...rest });
  }
  function Badge({
    tone,
    children
  }) {
    return /* @__PURE__ */ React.createElement("span", { className: tone ? `badge badge-${tone}` : "badge" }, children);
  }
  var AVATAR_TONES = 6;
  function Avatar({
    name,
    tinted,
    src,
    size
  }) {
    const [brokenSrc, setBrokenSrc] = (0, import_react5.useState)(null);
    const broken = Boolean(src) && brokenSrc === src;
    const setBroken = () => setBrokenSrc(src ?? null);
    const [paintedSrc, setPaintedSrc] = (0, import_react5.useState)(null);
    const painted = Boolean(src) && paintedSrc === src && !broken;
    const initials = name.split(/\s+/).filter(Boolean).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("");
    let tone = 0;
    if (tinted) {
      let hash = 0;
      for (const char of name) {
        hash = (hash + (char.codePointAt(0) ?? 0)) % AVATAR_TONES;
      }
      tone = hash;
    }
    const classes = ["avatar"];
    if (tinted) classes.push(`avatar-t${tone}`);
    if (size === "lg") classes.push("avatar-lg");
    if (src && !broken) classes.push("avatar-has-logo");
    if (painted) classes.push("avatar-painted");
    return /* @__PURE__ */ React.createElement("span", { className: classes.join(" ") }, src && !broken ? (
      // The monogram stays underneath: it is what the chip shows until the
      // image paints, and what is left if the image never does.
      /* @__PURE__ */ React.createElement(
        "img",
        {
          className: "avatar-img",
          src,
          alt: "",
          loading: "lazy",
          onError: setBroken,
          onLoad: () => setPaintedSrc(src ?? null)
        }
      )
    ) : null, !painted && initials);
  }
  function TextInput(props) {
    return /* @__PURE__ */ React.createElement("input", { ...props, className: `input ${props.className ?? ""}`.trim() });
  }
  function SearchField(props) {
    return /* @__PURE__ */ React.createElement("span", { className: "input-icon" }, /* @__PURE__ */ React.createElement(Search, { "aria-hidden": true }), /* @__PURE__ */ React.createElement(
      "input",
      {
        type: "search",
        ...props,
        className: `input ${props.className ?? ""}`.trim()
      }
    ));
  }
  function Textarea(props) {
    return /* @__PURE__ */ React.createElement(
      "textarea",
      {
        ...props,
        className: `textarea ${props.className ?? ""}`.trim()
      }
    );
  }
  function Toggle({
    kind,
    label,
    className,
    ...rest
  }) {
    return /* @__PURE__ */ React.createElement(
      "label",
      {
        className: ["checkfield", className ?? ""].filter(Boolean).join(" ")
      },
      /* @__PURE__ */ React.createElement("input", { type: kind, ...rest }),
      /* @__PURE__ */ React.createElement("span", null, label)
    );
  }
  function Checkbox(props) {
    return /* @__PURE__ */ React.createElement(Toggle, { kind: "checkbox", ...props });
  }
  function Radio(props) {
    return /* @__PURE__ */ React.createElement(Toggle, { kind: "radio", ...props });
  }
  function Field({
    label,
    hint,
    required,
    className,
    children
  }) {
    const id = (0, import_react5.useId)();
    const hintId = hint ? `${id}-hint` : void 0;
    return /* @__PURE__ */ React.createElement("div", { className: ["field", className ?? ""].filter(Boolean).join(" ") }, /* @__PURE__ */ React.createElement("label", { className: "t-label", htmlFor: id }, label, required && /* @__PURE__ */ React.createElement("span", { "aria-hidden": true }, " *")), children({ id, required, "aria-describedby": hintId }), hint && /* @__PURE__ */ React.createElement("p", { className: "t-caption", id: hintId }, hint));
  }
  function StatCard({
    label,
    value,
    detail,
    tone,
    source,
    alert,
    dot
  }) {
    return /* @__PURE__ */ React.createElement("section", { className: alert ? "stat-card stat-card-alert" : "stat-card" }, /* @__PURE__ */ React.createElement("span", { className: "stat-card-label t-caption" }, label, source && /* @__PURE__ */ React.createElement("span", { className: "stat-card-source" }, source)), /* @__PURE__ */ React.createElement(
      "span",
      {
        className: tone ? `stat-card-value t-h3 stat-card-${tone}` : "stat-card-value t-h3"
      },
      dot && tone && /* @__PURE__ */ React.createElement(
        "span",
        {
          className: `stat-card-dot stat-card-dot-${tone}`,
          "aria-hidden": "true"
        }
      ),
      value
    ), detail && /* @__PURE__ */ React.createElement("span", { className: "stat-card-detail t-caption" }, detail));
  }
  function Card({
    as = "section",
    inset,
    title,
    sub,
    actions,
    children,
    className,
    style,
    id,
    ariaLabel,
    role,
    testId,
    onSubmit
  }) {
    const Tag = as;
    return /* @__PURE__ */ React.createElement(
      Tag,
      {
        className: ["card", inset ? "card-inset" : "", className ?? ""].filter(Boolean).join(" "),
        style,
        id,
        "aria-label": ariaLabel,
        role,
        "data-testid": testId,
        onSubmit
      },
      title !== void 0 && /* @__PURE__ */ React.createElement(SectionHeader, { title, sub, actions }),
      children
    );
  }
  function Skeleton({
    width,
    height = 14
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: "skeleton", style: { width, height } });
  }
  function EmptyState({ children }) {
    return /* @__PURE__ */ React.createElement(Card, { as: "div", inset: true, className: "empty" }, children);
  }
  function SectionHeader({
    title,
    sub,
    actions,
    level = 2
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: "section-header" }, /* @__PURE__ */ React.createElement("div", { className: "section-header-text" }, level === 1 ? /* @__PURE__ */ React.createElement("h1", null, title) : /* @__PURE__ */ React.createElement("h2", null, title), sub && /* @__PURE__ */ React.createElement("span", { className: "sub" }, sub)), actions && /* @__PURE__ */ React.createElement("div", { className: "section-header-actions" }, actions));
  }
  function SegmentedControl({
    options,
    value,
    onChange,
    labels,
    label
  }) {
    return /* @__PURE__ */ React.createElement("fieldset", { className: "segmented", "aria-label": label }, options.map((option) => /* @__PURE__ */ React.createElement(
      "button",
      {
        key: option,
        type: "button",
        "aria-pressed": option === value,
        onClick: () => onChange(option)
      },
      labels[option]
    )));
  }
  function Kbd({ children }) {
    return /* @__PURE__ */ React.createElement("kbd", { className: "kbd" }, children);
  }
  function Modal({
    open,
    onClose,
    labelledBy,
    size = "default",
    placement = "center",
    children
  }) {
    const dialog = (0, import_react5.useRef)(null);
    (0, import_react5.useEffect)(() => {
      if (!open) {
        return;
      }
      const onKey = (event) => {
        if (event.key === "Escape") {
          onClose();
          return;
        }
        if (event.key === "Tab" && dialog.current) {
          keepTabInside(event, dialog.current);
        }
      };
      globalThis.addEventListener("keydown", onKey);
      return () => globalThis.removeEventListener("keydown", onKey);
    }, [open, onClose]);
    (0, import_react5.useEffect)(() => {
      if (!open) {
        return;
      }
      const opener = document.activeElement;
      const stops = dialog.current ? focusableWithin(dialog.current) : [];
      (stops[0] ?? dialog.current)?.focus();
      return () => {
        if (opener instanceof HTMLElement) {
          opener.focus();
        }
      };
    }, [open]);
    if (!open) {
      return null;
    }
    return (0, import_react_dom.createPortal)(
      // NOSONAR: backdrop dismiss only; keyboard path (Esc) handled by the effect above
      // biome-ignore lint/a11y/noStaticElementInteractions: backdrop dismiss is a convention; Esc is the keyboard path
      // biome-ignore lint/a11y/useKeyWithClickEvents: Esc handles the keyboard path above
      /* @__PURE__ */ React.createElement(
        "div",
        {
          className: placement === "right" ? "overlay overlay-right" : "overlay",
          onClick: (event) => {
            if (event.target === event.currentTarget) {
              onClose();
            }
          }
        },
        /* @__PURE__ */ React.createElement(
          "div",
          {
            role: "dialog",
            "aria-modal": "true",
            "aria-labelledby": labelledBy,
            className: modalClass(size, placement),
            ref: dialog,
            tabIndex: -1
          },
          children
        )
      ),
      document.body
    );
  }
  function modalClass(size, placement) {
    if (placement === "right") {
      return size === "wide" ? "modal modal-drawer modal-drawer-wide" : "modal modal-drawer";
    }
    return size === "wide" ? "modal modal-wide" : "modal";
  }
  function keepTabInside(event, dialog) {
    const stops = focusableWithin(dialog);
    if (stops.length === 0) {
      event.preventDefault();
      return;
    }
    const first = stops[0];
    const last = stops[stops.length - 1];
    const active = document.activeElement;
    const outside = !dialog.contains(active);
    const leavingBackwards = event.shiftKey && (active === first || outside);
    const leavingForwards = !event.shiftKey && (active === last || outside);
    if (!leavingBackwards && !leavingForwards) {
      return;
    }
    event.preventDefault();
    (leavingBackwards ? last : first).focus();
  }
  var FOCUSABLE = 'a[href], button, input, select, textarea, summary, [tabindex]:not([tabindex="-1"])';
  function focusableWithin(root) {
    return Array.from(root.querySelectorAll(FOCUSABLE)).filter(
      (element) => !element.hasAttribute("disabled") && element.tabIndex !== -1
    );
  }
  var BAND_STROKE = {
    met: "var(--online)",
    accent: "var(--accent)",
    behind: "var(--away)"
  };
  function AttainmentRing({
    pct,
    band,
    caption
  }) {
    const radius = 68;
    const circumference = 2 * Math.PI * radius;
    const fraction = Math.min(pct / 100, 1);
    const offset = circumference * (1 - fraction);
    return /* @__PURE__ */ React.createElement("div", { className: "attain-ring" }, /* @__PURE__ */ React.createElement("svg", { width: 160, height: 160, viewBox: "0 0 160 160", "aria-hidden": "true" }, /* @__PURE__ */ React.createElement(
      "circle",
      {
        cx: 80,
        cy: 80,
        r: radius,
        fill: "none",
        stroke: "var(--bgCard)",
        strokeWidth: 14
      }
    ), /* @__PURE__ */ React.createElement(
      "circle",
      {
        cx: 80,
        cy: 80,
        r: radius,
        fill: "none",
        stroke: BAND_STROKE[band],
        strokeWidth: 14,
        strokeLinecap: "round",
        strokeDasharray: circumference,
        strokeDashoffset: offset
      }
    )), /* @__PURE__ */ React.createElement("div", { className: "attain-ring-center" }, /* @__PURE__ */ React.createElement("span", { className: "attain-ring-pct t-mono" }, Math.round(pct), "%"), /* @__PURE__ */ React.createElement("span", { className: "attain-ring-lbl" }, caption)));
  }
  function DataTable({
    columns,
    rows,
    rowKey,
    onRowClick
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: "table-scroll" }, /* @__PURE__ */ React.createElement("table", { className: "table" }, /* @__PURE__ */ React.createElement("thead", null, /* @__PURE__ */ React.createElement("tr", null, columns.map((column) => /* @__PURE__ */ React.createElement("th", { key: column.key }, column.header)))), /* @__PURE__ */ React.createElement("tbody", null, rows.map((row) => /* @__PURE__ */ React.createElement(
      "tr",
      {
        key: rowKey(row),
        className: onRowClick ? "rowlink" : void 0,
        onClick: onRowClick ? () => onRowClick(row) : void 0
      },
      columns.map((column) => /* @__PURE__ */ React.createElement("td", { key: column.key }, column.render(row)))
    )))));
  }
  function OverflowMenu({
    label,
    children
  }) {
    const [open, setOpen] = (0, import_react5.useState)(false);
    const [everOpened, setEverOpened] = (0, import_react5.useState)(false);
    const wrap = (0, import_react5.useRef)(null);
    const trigger = (0, import_react5.useRef)(null);
    const panelId = (0, import_react5.useId)();
    (0, import_react5.useEffect)(() => {
      if (!open) {
        return;
      }
      const onKey = (event) => {
        if (event.key !== "Escape") {
          return;
        }
        if (document.querySelector(".overlay")) {
          return;
        }
        setOpen(false);
        trigger.current?.focus();
      };
      const onPointer = (event) => {
        if (!(event.target instanceof Node)) {
          return;
        }
        if (event.target instanceof Element && event.target.closest(".overlay")) {
          return;
        }
        if (!wrap.current?.contains(event.target)) {
          setOpen(false);
        }
      };
      globalThis.addEventListener("keydown", onKey);
      globalThis.addEventListener("mousedown", onPointer);
      return () => {
        globalThis.removeEventListener("keydown", onKey);
        globalThis.removeEventListener("mousedown", onPointer);
      };
    }, [open]);
    return /* @__PURE__ */ React.createElement("div", { className: "overflow-menu", ref: wrap }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        ref: trigger,
        className: "btn btn-ghost btn-sm overflow-menu-trigger",
        "aria-expanded": open,
        "aria-controls": panelId,
        "aria-label": label,
        title: label,
        onClick: () => {
          setEverOpened(true);
          setOpen((was) => !was);
        }
      },
      /* @__PURE__ */ React.createElement(Ellipsis, { "aria-hidden": "true", size: 16 })
    ), /* @__PURE__ */ React.createElement("div", { id: panelId, className: "overflow-menu-items", hidden: !open }, everOpened && children));
  }
  function Disclosure({
    summary,
    open,
    className,
    children
  }) {
    return /* @__PURE__ */ React.createElement(
      "details",
      {
        className: className ? `disclosure ${className}` : "disclosure",
        open
      },
      /* @__PURE__ */ React.createElement("summary", { className: "disclosure-summary" }, /* @__PURE__ */ React.createElement(ChevronRight, { className: "disclosure-chevron", "aria-hidden": "true" }), /* @__PURE__ */ React.createElement("span", { className: "t-label" }, summary)),
      /* @__PURE__ */ React.createElement("div", { className: "disclosure-body" }, children)
    );
  }

  // frontend/src/design-system/avatarstack.tsx
  init_define_import_meta_env();
  function AvatarStack({
    people,
    max = 5
  }) {
    const shown = people.slice(0, max);
    const rest = people.length - shown.length;
    return /* @__PURE__ */ React.createElement("span", { className: "avatar-stack" }, shown.map((person) => /* @__PURE__ */ React.createElement("span", { className: "avatar-stack-item", key: person.name }, /* @__PURE__ */ React.createElement(Avatar, { name: person.name, tinted: true }))), rest > 0 && /* @__PURE__ */ React.createElement("span", { className: "avatar-stack-more" }, "+", rest));
  }

  // frontend/src/design-system/composed.tsx
  init_define_import_meta_env();
  var import_react7 = __toESM(require_react_shim(), 1);

  // frontend/src/format/format.ts
  init_define_import_meta_env();
  var INTL_LOCALE = {
    de: "de-DE",
    en: "en-GB",
    // A100: unconfigured English is en-GB, not en-US
    vi: "vi-VN"
  };
  function formatMoney(amountMinor, currency, locale) {
    const formatter = new Intl.NumberFormat(INTL_LOCALE[locale], {
      style: "currency",
      currency
    });
    const digits = formatter.resolvedOptions().maximumFractionDigits ?? 2;
    return formatter.format(amountMinor / 10 ** digits);
  }
  function assertIanaZone(zone) {
    if (/^[+-]\d{2}:?\d{2}$/.test(zone) || /^(Etc\/)?GMT[+-]?\d*$/i.test(zone)) {
      throw new Error(
        `timezone must be an IANA name, got fixed offset "${zone}"`
      );
    }
    new Intl.DateTimeFormat("en-US", { timeZone: zone }).format();
  }
  function formatDate(utcIso, locale, zone) {
    assertIanaZone(zone);
    return new Intl.DateTimeFormat(INTL_LOCALE[locale], {
      timeZone: zone,
      day: "2-digit",
      month: "2-digit",
      year: "numeric"
    }).format(new Date(utcIso));
  }
  function formatDuration(ms, locale) {
    const days = Math.floor(ms / 864e5);
    const hours = Math.floor(ms % 864e5 / 36e5);
    const unit = new Intl.NumberFormat(INTL_LOCALE[locale], {
      style: "unit",
      unit: "day",
      unitDisplay: "narrow"
    });
    if (days >= 1) {
      return unit.format(days);
    }
    return new Intl.NumberFormat(INTL_LOCALE[locale], {
      style: "unit",
      unit: "hour",
      unitDisplay: "narrow"
    }).format(hours);
  }

  // frontend/src/design-system/trust.tsx
  init_define_import_meta_env();
  var import_react6 = __toESM(require_react_shim(), 1);
  function toEvidence(raw) {
    if (raw && typeof raw.snippet === "string" && typeof raw.source === "string") {
      return { snippet: raw.snippet, source: raw.source };
    }
    return null;
  }
  function AutonomyDot({ tier }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement(
      "span",
      {
        className: `dot dot-${tier}`,
        role: "img",
        "aria-label": tier === "auto" ? t("autonomy.auto") : t("autonomy.confirm")
      }
    );
  }
  var SOURCE_DISPLAY_MAX = 40;
  function shortenSource(source) {
    let display;
    try {
      const url = new URL(source);
      const host = url.hostname.replace(/^www\./, "");
      display = url.pathname === "" || url.pathname === "/" ? host : `${host}${url.pathname}`;
    } catch {
      display = source;
    }
    if (display.length <= SOURCE_DISPLAY_MAX) {
      return display;
    }
    const head = Math.ceil((SOURCE_DISPLAY_MAX - 1) / 2);
    const tail = Math.floor((SOURCE_DISPLAY_MAX - 1) / 2);
    return `${display.slice(0, head)}\u2026${display.slice(display.length - tail)}`;
  }
  function EvidenceChip({
    evidence,
    onOpen,
    collapsed
  }) {
    const t = useT();
    const [expanded, setExpanded] = (0, import_react6.useState)(false);
    const text = /* @__PURE__ */ React.createElement(React.Fragment, null, '"', evidence.snippet, '" \xB7 ', evidence.source);
    if (collapsed) {
      return /* @__PURE__ */ React.createElement("span", { className: "evidence-chip-collapsed" }, /* @__PURE__ */ React.createElement(
        "button",
        {
          type: "button",
          className: "evidence-chip evidence-chip-toggle",
          "aria-expanded": expanded,
          "aria-label": t("trust.evidenceFrom", {
            source: shortenSource(evidence.source)
          }),
          onClick: () => setExpanded((prev) => !prev)
        },
        /* @__PURE__ */ React.createElement(ChevronRight, { "aria-hidden": true }),
        shortenSource(evidence.source)
      ), expanded && /* @__PURE__ */ React.createElement("span", { className: "evidence-chip-snippet" }, '"', evidence.snippet, '"'));
    }
    if (onOpen) {
      return /* @__PURE__ */ React.createElement("button", { type: "button", className: "evidence-chip", onClick: onOpen }, text);
    }
    return /* @__PURE__ */ React.createElement("span", { className: "evidence-chip" }, text);
  }
  function ConfidenceMeter({
    level
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("span", { className: `confidence confidence-${level}` }, /* @__PURE__ */ React.createElement("span", { className: "dot" }), t(`confidence.${level}`));
  }
  function ProvenanceTag({
    provenance,
    // How a named human renders. The design system has no record lookups, so a
    // caller that can resolve a user id to a name supplies the element; without
    // one the tag says a person entered it without claiming which one.
    renderUser
  }) {
    const t = useT();
    if (provenance.kind === "agent") {
      return /* @__PURE__ */ React.createElement("span", { className: "provenance provenance-agent" }, t("trust.agentTag", { agent: provenance.agent }));
    }
    if (provenance.kind === "connector") {
      return /* @__PURE__ */ React.createElement("span", { className: "provenance provenance-agent" }, t("trust.connectorTag", { connector: provenance.connector }));
    }
    if (provenance.kind === "unknown") {
      return /* @__PURE__ */ React.createElement("span", { className: "provenance provenance-unknown" }, t("trust.sourceUnknown"));
    }
    if (provenance.self) {
      return /* @__PURE__ */ React.createElement("span", { className: "provenance provenance-human" }, t("trust.typedByYou"));
    }
    const named = provenance.userId ? renderUser?.(provenance.userId) : void 0;
    return /* @__PURE__ */ React.createElement("span", { className: "provenance provenance-human" }, named ? /* @__PURE__ */ React.createElement(React.Fragment, null, t("trust.typedByPrefix"), " ", named) : t("trust.typedByHuman"));
  }
  function ApprovalGate({
    onAccept,
    onEdit,
    onDismiss
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("div", { className: "approval-gate" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "btn btn-primary btn-sm",
        onClick: onAccept
      },
      t("trust.accept")
    ), /* @__PURE__ */ React.createElement("button", { type: "button", className: "btn btn-ghost btn-sm", onClick: onEdit }, t("trust.edit")), /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "btn btn-ghost btn-sm",
        onClick: onDismiss
      },
      t("trust.dismiss")
    ));
  }
  function StagingCard({ children }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("section", { className: "staging-card", "aria-label": t("trust.stagedProposal") }, children);
  }
  function StagedProposal({
    proposal,
    onResolve
  }) {
    const t = useT();
    const [state, setState] = (0, import_react6.useState)({ phase: "staged" });
    const resolve = (resolution) => {
      setState({ phase: "resolved", resolution });
      onResolve?.(resolution);
    };
    if (state.phase === "resolved") {
      const { resolution } = state;
      if (resolution.outcome === "dismissed") {
        return /* @__PURE__ */ React.createElement("p", { className: "t-small" }, t("trust.dismissed"));
      }
      const provenance = resolution.outcome === "edited" ? { kind: "human", self: true } : { kind: "agent", agent: proposal.agent };
      return /* @__PURE__ */ React.createElement("section", { className: "real-card", "aria-label": t("trust.resolvedValue") }, /* @__PURE__ */ React.createElement(ProvenanceTag, { provenance }), /* @__PURE__ */ React.createElement("p", { style: { marginTop: 8 } }, proposal.description, ": ", /* @__PURE__ */ React.createElement("strong", null, resolution.value)), proposal.evidence && /* @__PURE__ */ React.createElement(EvidenceChip, { evidence: proposal.evidence }));
    }
    return /* @__PURE__ */ React.createElement(StagingCard, null, /* @__PURE__ */ React.createElement("div", { style: { display: "flex", alignItems: "center", gap: 8 } }, /* @__PURE__ */ React.createElement(ProvenanceTag, { provenance: { kind: "agent", agent: proposal.agent } }), /* @__PURE__ */ React.createElement(ConfidenceMeter, { level: proposal.confidence })), /* @__PURE__ */ React.createElement("p", { style: { marginTop: 8 } }, proposal.description, ":", " ", /* @__PURE__ */ React.createElement("span", { className: "staged-value" }, proposal.value)), proposal.evidence && /* @__PURE__ */ React.createElement(EvidenceChip, { evidence: proposal.evidence }), state.phase === "editing" ? /* @__PURE__ */ React.createElement(
      "form",
      {
        className: "approval-gate",
        onSubmit: (event) => {
          event.preventDefault();
          resolve({ outcome: "edited", value: state.draft });
        }
      },
      /* @__PURE__ */ React.createElement(
        "input",
        {
          className: "staged-edit",
          "aria-label": t("trust.editValue", {
            description: proposal.description
          }),
          value: state.draft,
          onChange: (event) => setState({ phase: "editing", draft: event.target.value })
        }
      ),
      /* @__PURE__ */ React.createElement("button", { type: "submit", className: "btn btn-primary btn-sm" }, t("trust.save"))
    ) : /* @__PURE__ */ React.createElement(
      ApprovalGate,
      {
        onAccept: () => resolve({ outcome: "accepted", value: proposal.value }),
        onEdit: () => setState({ phase: "editing", draft: proposal.value }),
        onDismiss: () => resolve({ outcome: "dismissed" })
      }
    ));
  }
  function FieldDiff({
    oldValue,
    newValue
  }) {
    const t = useT();
    return (
      // A div, not a span: the long-value side below is a focusable scroll
      // container, which is flow content and invalid inside phrasing content.
      // The row still reads as one line — `.field-diff` is inline-flex.
      /* @__PURE__ */ React.createElement("div", { className: "field-diff" }, oldValue === null ? /* @__PURE__ */ React.createElement("span", { className: "field-diff-empty" }, t("history.created")) : /* @__PURE__ */ React.createElement(
        DiffSide,
        {
          className: "field-diff-from",
          value: oldValue,
          label: t("history.oldValue")
        }
      ), /* @__PURE__ */ React.createElement(ArrowRight, { className: "field-diff-arrow", "aria-hidden": true, size: 14 }), newValue === null ? /* @__PURE__ */ React.createElement("span", { className: "field-diff-empty" }, t("history.cleared")) : /* @__PURE__ */ React.createElement(
        DiffSide,
        {
          className: "field-diff-to",
          value: newValue,
          label: t("history.newValue")
        }
      ))
    );
  }
  var DIFF_SCROLLS_ABOVE = 160;
  function DiffSide({
    className,
    value,
    label
  }) {
    if (value.length <= DIFF_SCROLLS_ABOVE) {
      return /* @__PURE__ */ React.createElement("span", { className }, value);
    }
    return (
      // The tab stop is the point: WCAG 2.1.1 requires a scrollable region to be
      // operable by keyboard, and without it the text below the fold cannot be
      // reached by anyone not using a mouse.
      //
      // A div rather than a named `section`, because a named section IS a
      // landmark — and one history can hold dozens of long diffs, which would
      // put dozens of regions in a screen reader's landmark list and bury the
      // page's real ones. The label still names this control; it just does not
      // claim to be a division of the page.
      /* @__PURE__ */ React.createElement(
        "div",
        {
          className: `${className} field-diff-long`,
          tabIndex: 0
        },
        /* @__PURE__ */ React.createElement("span", { className: "sr-only" }, label),
        value
      )
    );
  }
  function PassportChip({ id }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("span", { className: "passport-chip", title: t("history.passport") }, id);
  }

  // frontend/src/design-system/composed.tsx
  function MorningBriefItem({
    item,
    onResolve
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("article", { className: "brief-item card" }, /* @__PURE__ */ React.createElement("div", { className: "brief-head" }, /* @__PURE__ */ React.createElement("span", { className: "brief-rank" }, "#", item.rank), /* @__PURE__ */ React.createElement("span", { className: "brief-title" }, item.title), /* @__PURE__ */ React.createElement(ConfidenceMeter, { level: item.confidence })), item.evidence && /* @__PURE__ */ React.createElement(EvidenceChip, { evidence: item.evidence }), item.proposal && /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement("span", { className: "brief-nothing-sent" }, /* @__PURE__ */ React.createElement(AutonomyDot, { tier: "confirm" }), t("brief.nothingSent")), /* @__PURE__ */ React.createElement(StagedProposal, { proposal: item.proposal, onResolve })));
  }
  function DealCard({
    deal,
    onOpen,
    dragHandlers
  }) {
    const t = useT();
    const { locale } = useLocale();
    const classes = [
      "deal-card",
      deal.stalled ? "stalled" : "",
      deal.staged ? "staged" : "",
      deal.archived ? "archived" : ""
    ].filter(Boolean).join(" ");
    return /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: classes,
        "data-deal": deal.id,
        onClick: () => onOpen?.(deal),
        ...dragHandlers
      },
      /* @__PURE__ */ React.createElement("span", { className: "deal-name" }, deal.name),
      deal.org && /* @__PURE__ */ React.createElement("span", { className: "deal-org" }, /* @__PURE__ */ React.createElement(Avatar, { name: deal.org, src: deal.orgLogoUrl, tinted: true }), /* @__PURE__ */ React.createElement("span", { className: "deal-org-name" }, deal.org)),
      /* @__PURE__ */ React.createElement("span", { className: "deal-meta" }, /* @__PURE__ */ React.createElement("span", { className: "deal-value" }, formatMoney(deal.valueMinor, deal.currency, locale)), /* @__PURE__ */ React.createElement("span", null, formatDuration(deal.ageMs, locale)), deal.archived && /* @__PURE__ */ React.createElement(Badge, null, t("deal.archived")), deal.stalled && /* @__PURE__ */ React.createElement(Badge, { tone: "warn" }, t("deal.stalled")), deal.singleThreaded && /* @__PURE__ */ React.createElement(Badge, { tone: "danger" }, t("deal.singleThreaded")), deal.staged && /* @__PURE__ */ React.createElement(Badge, { tone: "ai" }, t("deal.staged")))
    );
  }
  function PipelineBoard({
    columns,
    onOpen,
    columnExtras,
    cardDragHandlers,
    columnDropHandlers
  }) {
    const t = useT();
    const { locale } = useLocale();
    return /* @__PURE__ */ React.createElement("div", { className: "board" }, columns.map((column) => /* @__PURE__ */ React.createElement(
      "section",
      {
        key: column.stage,
        className: "board-col",
        "data-stage": column.stage,
        "aria-label": column.label,
        ...columnDropHandlers?.(column)
      },
      /* @__PURE__ */ React.createElement("div", { className: "board-col-head" }, /* @__PURE__ */ React.createElement("span", { className: "stage" }, column.label), /* @__PURE__ */ React.createElement("span", { className: "prob" }, column.probabilityPct, "%")),
      /* @__PURE__ */ React.createElement("div", { className: "board-col-sub" }, /* @__PURE__ */ React.createElement("span", { className: "board-col-total" }, !column.sumHidden && /* @__PURE__ */ React.createElement("span", { className: "board-col-money" }, formatMoney(column.rawMinor, column.currency, locale)), /* @__PURE__ */ React.createElement("span", null, t("board.count", { count: column.deals.length }))), !column.sumHidden && /* @__PURE__ */ React.createElement("span", { className: "board-col-weighted" }, t("board.weighted", {
        value: formatMoney(
          column.weightedMinor,
          column.currency,
          locale
        )
      }))),
      column.deals.map((deal) => /* @__PURE__ */ React.createElement(
        DealCard,
        {
          key: deal.id,
          deal,
          onOpen,
          dragHandlers: cardDragHandlers?.(deal, column)
        }
      )),
      columnExtras?.(column)
    )));
  }
  var TIMELINE_ICON = {
    email: Mail,
    meeting: CalendarClock,
    note: StickyNote,
    call: Phone,
    task: SquareCheckBig,
    whatsapp: MessageCircle,
    telegram: Send,
    change: PencilLine
  };
  function actionsPlacement(actions, inline, controls) {
    if (!actions) {
      return "none";
    }
    if (inline) {
      return "inline";
    }
    return controls ? "controls" : "below";
  }
  function RecordHead({
    name,
    avatarSrc,
    nameBadge,
    subtitle,
    pulse,
    badges,
    controls,
    actions,
    actionsAt,
    wide
  }) {
    return /* @__PURE__ */ React.createElement("header", { className: wide ? "record-head record-head-wide" : "record-head" }, /* @__PURE__ */ React.createElement(Avatar, { name, src: avatarSrc, size: "lg" }), /* @__PURE__ */ React.createElement("div", { className: "record-id" }, /* @__PURE__ */ React.createElement("div", { className: "record-name-row" }, /* @__PURE__ */ React.createElement("h1", null, name), nameBadge), subtitle && /* @__PURE__ */ React.createElement("div", { className: "record-sub" }, subtitle), pulse && /* @__PURE__ */ React.createElement("div", { className: "record-pulse" }, pulse)), badges && /* @__PURE__ */ React.createElement("div", { className: "record-badges" }, badges), controls && /* @__PURE__ */ React.createElement("div", { className: "record-controls" }, controls, actionsAt === "controls" && /* @__PURE__ */ React.createElement("div", { className: "record-actions" }, actions)), actionsAt === "inline" && /* @__PURE__ */ React.createElement("div", { className: "record-actions record-actions-inline" }, actions));
  }
  function RecordView({
    name,
    avatarSrc,
    nameBadge,
    subtitle,
    badges,
    pulse,
    actions,
    controls,
    wide,
    actionsInline,
    band,
    rail,
    railLabel,
    aside,
    asideLabel,
    timeline,
    timelineGroups,
    onOpenThread,
    timelineHeader,
    timelineFooter,
    timelineNotice,
    zone,
    children
  }) {
    const t = useT();
    const zones = zoneClass(Boolean(rail), Boolean(aside));
    const headerWide = Boolean(controls) || Boolean(actionsInline) || wide;
    const actionsAt = actionsPlacement(actions, actionsInline, controls);
    return /* @__PURE__ */ React.createElement("div", null, /* @__PURE__ */ React.createElement(
      RecordHead,
      {
        name,
        avatarSrc,
        nameBadge,
        subtitle,
        pulse,
        badges,
        controls,
        actions,
        actionsAt,
        wide: Boolean(headerWide)
      }
    ), actionsAt === "below" && /* @__PURE__ */ React.createElement("div", { className: "record-actions" }, actions), band && /* @__PURE__ */ React.createElement("div", { className: "record-band" }, band), /* @__PURE__ */ React.createElement("div", { className: zones }, rail && /* @__PURE__ */ React.createElement(
      "aside",
      {
        className: "record-rail",
        "aria-label": railLabel ?? t("record.profile")
      },
      rail
    ), /* @__PURE__ */ React.createElement("div", { className: "record-main" }, children, timeline && /* @__PURE__ */ React.createElement("section", { "aria-label": t("record.timeline") }, /* @__PURE__ */ React.createElement("h2", { className: "t-sub" }, t("record.timeline")), timelineHeader, timelineNotice ?? (timelineGroups ? /* @__PURE__ */ React.createElement(
      GroupedTimelineList,
      {
        groups: timelineGroups,
        zone,
        onOpenThread
      }
    ) : /* @__PURE__ */ React.createElement(TimelineList, { entries: timeline, zone })), timelineFooter)), aside && /* @__PURE__ */ React.createElement(
      "aside",
      {
        className: "record-aside",
        "aria-label": asideLabel ?? t("record.context")
      },
      aside
    )));
  }
  function zoneClass(hasRail, hasAside) {
    if (hasRail && hasAside) {
      return "record-zones record-zones-both";
    }
    if (hasRail) {
      return "record-zones record-zones-rail";
    }
    if (hasAside) {
      return "record-zones record-zones-aside";
    }
    return void 0;
  }
  function TimelineText({ text }) {
    const t = useT();
    const [open, setOpen] = (0, import_react7.useState)(false);
    const [clipped, setClipped] = (0, import_react7.useState)(false);
    const bodyRef = (0, import_react7.useRef)(null);
    const trimmed = text.trim();
    (0, import_react7.useLayoutEffect)(() => {
      const el = bodyRef.current;
      if (!el || open || !trimmed) {
        return;
      }
      const measure = () => setClipped(el.scrollHeight > el.clientHeight + 1);
      measure();
      if (typeof ResizeObserver === "undefined") {
        return;
      }
      const observer = new ResizeObserver(measure);
      observer.observe(el);
      return () => observer.disconnect();
    }, [open, trimmed]);
    if (!trimmed) {
      return null;
    }
    return /* @__PURE__ */ React.createElement("span", { className: "tl-text" }, /* @__PURE__ */ React.createElement("span", { ref: bodyRef, className: open ? "tl-text-full" : "tl-text-clamp" }, trimmed), (clipped || open) && /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "tl-text-toggle",
        "aria-expanded": open,
        onClick: () => setOpen(!open)
      },
      open ? t("timeline.textLess") : t("timeline.textMore")
    ));
  }
  function directionClass(direction) {
    if (direction === "outbound") {
      return "tl-out";
    }
    return direction === "inbound" ? "tl-in" : "";
  }
  function TimelineList({
    entries,
    zone
  }) {
    return /* @__PURE__ */ React.createElement("ul", { className: "timeline" }, entries.map((entry) => /* @__PURE__ */ React.createElement(TimelineRow, { key: entry.id, entry, zone })));
  }
  function GroupedTimelineList({
    groups,
    zone,
    onOpenThread
  }) {
    return /* @__PURE__ */ React.createElement("ul", { className: "timeline" }, groups.map(
      (group) => group.kind === "single" ? /* @__PURE__ */ React.createElement(TimelineRow, { key: group.id, entry: group.entries[0], zone }) : /* @__PURE__ */ React.createElement(
        TimelineGroupRow,
        {
          key: group.id,
          group,
          zone,
          onOpenThread
        }
      )
    ));
  }
  function groupCountLabel(group, t) {
    const count = group.entries.length;
    if (group.kind === "bulk") {
      return count === 1 ? t("timeline.group.bulkOne") : t("timeline.group.bulk", { count });
    }
    return count === 1 ? t("timeline.group.threadOne") : t("timeline.group.thread", { count });
  }
  function TimelineGroupRow({
    group,
    zone,
    onOpenThread
  }) {
    const { locale } = useLocale();
    const t = useT();
    const [open, setOpen] = (0, import_react7.useState)(false);
    const newest = group.entries[0];
    const Icon2 = TIMELINE_ICON[newest.kind];
    const threadKey = newest.threadKey;
    return /* @__PURE__ */ React.createElement("li", { className: directionClass(newest.direction) }, /* @__PURE__ */ React.createElement("span", { className: "tl-icon" }, /* @__PURE__ */ React.createElement(Icon2, { "aria-hidden": true })), /* @__PURE__ */ React.createElement("div", { className: "tl-body" }, /* @__PURE__ */ React.createElement("span", { className: "tl-title" }, newest.title), /* @__PURE__ */ React.createElement("span", { className: "tl-meta" }, /* @__PURE__ */ React.createElement("span", { className: "tl-group-count" }, groupCountLabel(group, t)), /* @__PURE__ */ React.createElement("span", null, formatDate(newest.atIso, locale, zone)), /* @__PURE__ */ React.createElement(ProvenanceTag, { provenance: newest.provenance }), /* @__PURE__ */ React.createElement(Button, { small: true, "aria-expanded": open, onClick: () => setOpen(!open) }, open ? t("timeline.group.collapse") : t("timeline.group.expand")), group.partial && (threadKey && onOpenThread ? /* @__PURE__ */ React.createElement(Button, { small: true, onClick: () => onOpenThread(threadKey) }, t("timeline.group.openThread")) : /* @__PURE__ */ React.createElement("span", { className: "t-caption" }, t("timeline.group.mayContinue")))), open && /* @__PURE__ */ React.createElement("ul", { className: "timeline tl-group-members" }, group.entries.map((entry) => /* @__PURE__ */ React.createElement(TimelineRow, { key: entry.id, entry, zone })))));
  }
  function TimelineRow({
    entry,
    zone
  }) {
    const { locale } = useLocale();
    const t = useT();
    const Icon2 = TIMELINE_ICON[entry.kind];
    return /* @__PURE__ */ React.createElement("li", { className: directionClass(entry.direction) }, /* @__PURE__ */ React.createElement("span", { className: "tl-icon" }, /* @__PURE__ */ React.createElement(Icon2, { "aria-hidden": true })), /* @__PURE__ */ React.createElement("div", { className: "tl-body" }, /* @__PURE__ */ React.createElement("span", { className: "tl-title" }, entry.title), entry.body && /* @__PURE__ */ React.createElement(TimelineText, { text: entry.body }), entry.detail, /* @__PURE__ */ React.createElement("span", { className: "tl-meta" }, entry.direction && /* @__PURE__ */ React.createElement("span", { className: "tl-direction" }, entry.direction === "outbound" ? t("timeline.sent") : t("timeline.received")), /* @__PURE__ */ React.createElement("span", null, formatDate(entry.atIso, locale, zone)), /* @__PURE__ */ React.createElement(ProvenanceTag, { provenance: entry.provenance }), entry.via)), entry.actions && /* @__PURE__ */ React.createElement("span", { className: "tl-actions" }, entry.actions));
  }

  // frontend/src/design-system/confirmmodal.tsx
  init_define_import_meta_env();
  var import_react8 = __toESM(require_react_shim(), 1);
  function ConfirmModal({
    open,
    onClose,
    title,
    tier,
    confirmLabel,
    confirmVariant = "primary",
    confirmDisabled = false,
    onConfirm,
    pending,
    error,
    size,
    placement,
    children
  }) {
    const t = useT();
    const headingId = (0, import_react8.useId)();
    return /* @__PURE__ */ React.createElement(
      Modal,
      {
        open,
        onClose,
        labelledBy: headingId,
        size,
        placement
      },
      /* @__PURE__ */ React.createElement("h2", { id: headingId, className: "t-h2", style: { marginBottom: 12 } }, tier && /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(AutonomyDot, { tier }), " "), title),
      children,
      error && // role="alert" (assertive live region) so a screen reader announces the
      // mutation failure when it appears — e.g. a rejected reset confirmation.
      /* @__PURE__ */ React.createElement(
        "p",
        {
          className: "t-caption",
          role: "alert",
          style: { color: "var(--danger)" }
        },
        error
      ),
      /* @__PURE__ */ React.createElement("div", { className: "actions" }, /* @__PURE__ */ React.createElement(Button, { onClick: onClose, disabled: pending }, t("create.cancel")), /* @__PURE__ */ React.createElement(
        Button,
        {
          variant: confirmVariant,
          onClick: onConfirm,
          disabled: pending || confirmDisabled
        },
        confirmLabel
      ))
    );
  }

  // frontend/src/design-system/evidencemark.tsx
  init_define_import_meta_env();
  var import_react9 = __toESM(require_react_shim(), 1);
  var closeOpenMark = null;
  function EvidenceMark({
    value,
    source,
    onOpenHistory,
    historyLabel
  }) {
    const t = useT();
    const [open, setOpen] = (0, import_react9.useState)(false);
    const panelId = (0, import_react9.useId)();
    const triggerRef = (0, import_react9.useRef)(null);
    const panelRef = (0, import_react9.useRef)(null);
    (0, import_react9.useEffect)(() => {
      if (!open) {
        return;
      }
      const close = () => setOpen(false);
      closeOpenMark?.();
      closeOpenMark = close;
      return () => {
        if (closeOpenMark === close) {
          closeOpenMark = null;
        }
      };
    }, [open]);
    (0, import_react9.useEffect)(() => {
      if (!open) {
        return;
      }
      const onKey = (event) => {
        if (event.key === "Escape") {
          setOpen(false);
          triggerRef.current?.focus();
        }
      };
      const onPointer = (event) => {
        const target = event.target;
        if (!(target instanceof Node)) {
          setOpen(false);
          return;
        }
        if (!panelRef.current?.contains(target) && !triggerRef.current?.contains(target)) {
          setOpen(false);
        }
      };
      globalThis.addEventListener("keydown", onKey);
      globalThis.addEventListener("mousedown", onPointer);
      return () => {
        globalThis.removeEventListener("keydown", onKey);
        globalThis.removeEventListener("mousedown", onPointer);
      };
    }, [open]);
    if (!source) {
      return /* @__PURE__ */ React.createElement("span", null, value);
    }
    return /* @__PURE__ */ React.createElement("span", { className: "evmark" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        ref: triggerRef,
        type: "button",
        className: "evmark-trigger",
        "aria-expanded": open,
        "aria-controls": open ? panelId : void 0,
        "aria-label": t("evidence.explain", { value }),
        onClick: () => setOpen((was) => !was)
      },
      value
    ), open && // A named section rather than a dialog: this is a disclosure beside
    // the value, not a modal — the page behind it stays usable and
    // nothing here traps focus. The accessible name makes it a landmark
    // a screen reader can jump to, and only one is ever open.
    /* @__PURE__ */ React.createElement(
      "section",
      {
        ref: panelRef,
        id: panelId,
        className: "evmark-panel",
        "aria-label": t("evidence.explain", { value })
      },
      /* @__PURE__ */ React.createElement("p", { className: "evmark-row" }, /* @__PURE__ */ React.createElement(ProvenanceTag, { provenance: source.provenance }), source.confidence && /* @__PURE__ */ React.createElement("span", { className: "evmark-confidence" }, t(`confidence.${source.confidence}`))),
      source.snippet && /* @__PURE__ */ React.createElement("blockquote", { className: "evmark-snippet" }, source.snippet),
      source.sourceUrl && /* @__PURE__ */ React.createElement("p", { className: "evmark-source t-mono" }, source.sourceUrl),
      source.at && /* @__PURE__ */ React.createElement("p", { className: "evmark-at" }, source.at),
      onOpenHistory && /* @__PURE__ */ React.createElement(
        "button",
        {
          type: "button",
          className: "btn btn-ghost btn-sm",
          onClick: () => {
            setOpen(false);
            onOpenHistory();
          }
        },
        historyLabel ?? t("evidence.fullHistory")
      )
    ));
  }

  // frontend/src/design-system/explain.tsx
  init_define_import_meta_env();
  var import_react10 = __toESM(require_react_shim(), 1);
  function ExplainNumber({
    money,
    workspaceZone
  }) {
    const t = useT();
    const { locale } = useLocale();
    const [open, setOpen] = (0, import_react10.useState)(false);
    return /* @__PURE__ */ React.createElement("span", { className: "explain" }, /* @__PURE__ */ React.createElement("strong", { "data-testid": "explained-base" }, formatMoney(money.baseValueMinor, money.baseCurrency, locale)), /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "iconbtn explain-toggle",
        "aria-label": t("explain.open"),
        "aria-expanded": open,
        onClick: () => setOpen((value) => !value)
      },
      /* @__PURE__ */ React.createElement(Info, { "aria-hidden": true })
    ), open && /* @__PURE__ */ React.createElement("div", { className: "explain-pop card", role: "note" }, /* @__PURE__ */ React.createElement("p", { className: "t-label" }, t("explain.title")), /* @__PURE__ */ React.createElement("ul", { className: "explain-rows" }, money.rows.map((row) => /* @__PURE__ */ React.createElement("li", { key: `${row.label}-${row.rateDate}` }, /* @__PURE__ */ React.createElement("span", { className: "t-caption" }, row.label), /* @__PURE__ */ React.createElement("span", { className: "t-mono" }, formatMoney(
      row.nativeAmountMinor,
      row.nativeCurrency,
      locale
    )), /* @__PURE__ */ React.createElement("span", { className: "t-small" }, t("explain.rate", {
      rate: row.rate,
      date: formatDate(row.rateDate, locale, workspaceZone)
    })))))));
  }

  // frontend/src/design-system/fieldgrid.tsx
  init_define_import_meta_env();
  function FieldGrid({ children }) {
    return /* @__PURE__ */ React.createElement("div", { className: "fieldgrid" }, children);
  }
  function FieldRow({
    label,
    children
  }) {
    return /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement("span", { className: "fieldgrid-label" }, label), /* @__PURE__ */ React.createElement("span", { className: "fieldgrid-value" }, children));
  }

  // frontend/src/design-system/inlinechoice.tsx
  init_define_import_meta_env();
  var import_react13 = __toESM(require_react_shim(), 1);

  // frontend/src/design-system/select.tsx
  init_define_import_meta_env();
  var import_react12 = __toESM(require_react_shim(), 1);
  var import_react_dom2 = __toESM(require_react_dom_shim(), 1);

  // frontend/src/design-system/motion.ts
  init_define_import_meta_env();
  var import_react11 = __toESM(require_react_shim(), 1);
  function usePrefersReducedMotion() {
    const [reduced, setReduced] = (0, import_react11.useState)(() => matches());
    (0, import_react11.useEffect)(() => {
      const query = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)");
      if (!query) {
        return;
      }
      const listen = () => setReduced(query.matches);
      query.addEventListener("change", listen);
      return () => query.removeEventListener("change", listen);
    }, []);
    return reduced;
  }
  function matches() {
    return globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
  }
  function useTypeStream(text, { speed = 34, startDelay = 0, enabled = true } = {}) {
    const reduced = usePrefersReducedMotion();
    const [shown, setShown] = (0, import_react11.useState)("");
    const [done, setDone] = (0, import_react11.useState)(false);
    (0, import_react11.useEffect)(() => {
      if (!enabled) {
        setShown("");
        setDone(false);
        return;
      }
      const finish = () => {
        setShown(text);
        setDone(true);
      };
      if (reduced || document.hidden) {
        finish();
        return;
      }
      setShown("");
      setDone(false);
      let index = 0;
      let timer;
      const tick = () => {
        index += 1;
        setShown(text.slice(0, index));
        if (index < text.length) {
          timer = setTimeout(tick, speed);
        } else {
          setDone(true);
        }
      };
      timer = setTimeout(tick, startDelay);
      const onVisibility = () => {
        if (document.hidden) {
          clearTimeout(timer);
          finish();
        }
      };
      document.addEventListener("visibilitychange", onVisibility);
      return () => {
        clearTimeout(timer);
        document.removeEventListener("visibilitychange", onVisibility);
      };
    }, [text, speed, startDelay, enabled, reduced]);
    return { shown, done };
  }
  var INTRO_MS = 2400;
  var INTRO_UNTIL = "marginceIntroUntil";
  function useDocumentIntro() {
    const [play] = (0, import_react11.useState)(() => {
      const root = document.documentElement;
      const until = Number(root.dataset[INTRO_UNTIL]);
      if (Number.isFinite(until)) {
        return performance.now() < until;
      }
      root.dataset[INTRO_UNTIL] = String(performance.now() + INTRO_MS);
      return true;
    });
    return play;
  }

  // frontend/src/design-system/select.tsx
  var ANCHOR_GAP = 4;
  var VIEWPORT_MARGIN = 8;
  var MIN_ROOM = 96;
  var TYPEAHEAD_RESET_MS = 500;
  function frameFor(rect, view) {
    const roomBelow = view.height - rect.bottom - ANCHOR_GAP - VIEWPORT_MARGIN;
    const roomAbove = rect.top - ANCHOR_GAP - VIEWPORT_MARGIN;
    const flip = roomBelow < MIN_ROOM && roomAbove > roomBelow;
    const rightEdge = view.width - rect.width - VIEWPORT_MARGIN;
    const frame = {
      left: Math.max(VIEWPORT_MARGIN, Math.min(rect.left, rightEdge)),
      width: rect.width,
      // The room on the side it opens on is a CEILING, never a floor. On a short
      // viewport — or at browser zoom, which shrinks the viewport in CSS pixels —
      // both sides can be under MIN_ROOM, and a popup allowed 96px in 40px of room
      // runs off the screen with its last options unreachable. It takes the room
      // there is and scrolls inside it. Zero is the floor because a negative
      // max-height is not a length.
      maxHeight: Math.max(flip ? roomAbove : roomBelow, 0)
    };
    return flip ? { ...frame, bottom: view.height - rect.top + ANCHOR_GAP, above: true } : { ...frame, top: rect.bottom + ANCHOR_GAP, above: false };
  }
  function outOfView(rect, viewHeight) {
    const laidOut = rect.width > 0 || rect.height > 0;
    return laidOut && (rect.bottom <= 0 || rect.top >= viewHeight);
  }
  function useAnchoredPopup(anchor, popup, open, onLost) {
    const [frame, setFrame] = (0, import_react12.useState)(null);
    (0, import_react12.useLayoutEffect)(() => {
      if (!open) {
        setFrame(null);
        return;
      }
      const place = (event) => {
        const scrolled = event?.target;
        if (scrolled instanceof Node && popup.current?.contains(scrolled)) {
          return;
        }
        const element = anchor.current;
        if (!element) {
          return;
        }
        const rect = element.getBoundingClientRect();
        const view = {
          width: globalThis.innerWidth,
          height: globalThis.innerHeight
        };
        if (outOfView(rect, view.height)) {
          onLost();
          return;
        }
        setFrame(frameFor(rect, view));
      };
      place();
      globalThis.addEventListener("scroll", place, true);
      globalThis.addEventListener("resize", place);
      return () => {
        globalThis.removeEventListener("scroll", place, true);
        globalThis.removeEventListener("resize", place);
      };
    }, [open, anchor, popup, onLost]);
    return frame;
  }
  function useDismissOnOutsidePress(open, dismiss, trigger, popup) {
    (0, import_react12.useEffect)(() => {
      if (!open) {
        return;
      }
      const onPointerDown = (event) => {
        const target = event.target;
        if (!(target instanceof Node)) {
          return;
        }
        if (trigger.current?.contains(target) || popup.current?.contains(target)) {
          return;
        }
        dismiss();
      };
      globalThis.addEventListener("pointerdown", onPointerDown, true);
      return () => globalThis.removeEventListener("pointerdown", onPointerDown, true);
    }, [open, dismiss, trigger, popup]);
  }
  function stepEnabled(options, from, step) {
    for (let index = from; index >= 0 && index < options.length; index += step) {
      if (!options[index]?.disabled) {
        return index;
      }
    }
    return -1;
  }
  function intentFor(key, open) {
    if (!open) {
      if (key === "ArrowUp") {
        return { act: "open", step: -1 };
      }
      const opens = key === "ArrowDown" || key === "Enter" || key === " ";
      return opens ? { act: "open", step: 1 } : null;
    }
    switch (key) {
      case "ArrowDown":
        return { act: "move", step: 1 };
      case "ArrowUp":
        return { act: "move", step: -1 };
      case "Home":
        return { act: "edge", step: 1 };
      case "End":
        return { act: "edge", step: -1 };
      case "Enter":
      case " ":
        return { act: "commit" };
      case "Escape":
        return { act: "cancel" };
      case "Tab":
        return { act: "leave" };
      default:
        return key.length === 1 ? { act: "search", char: key } : null;
    }
  }
  function keyDownHandler(open, actions) {
    return (event) => {
      if (event.altKey || event.ctrlKey || event.metaKey) {
        return;
      }
      const intent = intentFor(event.key, open);
      if (!intent) {
        return;
      }
      if (intent.act !== "leave") {
        event.preventDefault();
        event.stopPropagation();
      }
      switch (intent.act) {
        case "open":
          return actions.openFrom(intent.step);
        case "move":
          return actions.moveBy(intent.step);
        case "edge":
          return actions.toEdge(intent.step);
        case "commit":
          return actions.commitActive();
        case "cancel":
          return actions.cancel();
        case "leave":
          return actions.leave();
        case "search":
          return actions.search(intent.char);
      }
    };
  }
  function typeaheadMatch(options, buffer, char, now) {
    const carried = now - buffer.at < TYPEAHEAD_RESET_MS;
    const query = (carried ? buffer.query : "") + char.toLowerCase();
    const hit = options.findIndex(
      (option) => !option.disabled && option.label.toLowerCase().startsWith(query)
    );
    return { query, at: now, hit };
  }
  function startingActive(options, selectedIndex, step) {
    if (selectedIndex !== -1 && !options[selectedIndex]?.disabled) {
      return selectedIndex;
    }
    return stepEnabled(options, step === 1 ? 0 : options.length - 1, step);
  }
  function useSelectListbox(options, value, onChange, openOnMount, onCancel, onLeave) {
    const selectedIndex = options.findIndex((option) => option.value === value);
    const edge = (step) => stepEnabled(options, step === 1 ? 0 : options.length - 1, step);
    const [open, setOpen] = (0, import_react12.useState)(openOnMount);
    const [active, setActive] = (0, import_react12.useState)(
      () => openOnMount ? startingActive(options, selectedIndex, 1) : -1
    );
    const trigger = (0, import_react12.useRef)(null);
    const popup = (0, import_react12.useRef)(null);
    const typed = (0, import_react12.useRef)({ query: "", at: 0 });
    const listboxId = (0, import_react12.useId)();
    (0, import_react12.useEffect)(() => {
      if (openOnMount) {
        trigger.current?.focus();
      }
    }, []);
    const abandon = (0, import_react12.useCallback)(() => {
      setOpen(false);
      onCancel?.();
    }, [onCancel]);
    const frame = useAnchoredPopup(trigger, popup, open, abandon);
    useDismissOnOutsidePress(open, abandon, trigger, popup);
    useActiveOptionVisible(open, active, listboxId);
    const openFrom = (step) => {
      setActive(startingActive(options, selectedIndex, step));
      setOpen(true);
    };
    const commit = (index) => {
      const option = options[index];
      if (!option || option.disabled) {
        return;
      }
      onChange(option.value);
      setOpen(false);
      trigger.current?.focus();
    };
    const search = (char) => {
      const match = typeaheadMatch(options, typed.current, char, Date.now());
      typed.current = { query: match.query, at: match.at };
      if (match.hit !== -1) {
        setActive(match.hit);
      }
    };
    const actions = {
      openFrom,
      moveBy: (step) => {
        const from = active === -1 ? edge(step) : active + step;
        const next = stepEnabled(options, from, step);
        if (next !== -1) {
          setActive(next);
        }
      },
      toEdge: (step) => setActive(edge(step)),
      commitActive: () => commit(active),
      cancel: () => {
        trigger.current?.focus();
        abandon();
      },
      // Tab already moved focus forward — that is the browser's own default,
      // which the keydown handler above deliberately leaves unclaimed. Closing
      // through `abandon` would fire `onCancel`, and a caller that restores
      // focus on cancel (InlineChoice) would then yank it straight back to the
      // trigger the reader just left. `onLeave` tells that caller apart from a
      // real cancel so it knows not to.
      leave: () => {
        setOpen(false);
        onLeave?.();
      },
      search
    };
    return {
      open,
      active,
      frame,
      trigger,
      popup,
      listboxId,
      optionDomId: (index) => `${listboxId}-option-${index}`,
      onKeyDown: keyDownHandler(open, actions),
      // Pressing the trigger a second time closes on nothing chosen, which is
      // the same answer as Escape and as a press outside, so it leaves through
      // `abandon` like they do. Closed with `setOpen` alone it would be the one
      // dismissal a caller is never told about, and InlineChoice would sit in
      // its editing view with no list beneath it.
      onTriggerClick: () => open ? abandon() : openFrom(1),
      pick: commit,
      hover: setActive
    };
  }
  function useActiveOptionVisible(open, active, listboxId) {
    (0, import_react12.useEffect)(() => {
      if (!open || active === -1) {
        return;
      }
      const element = document.getElementById(`${listboxId}-option-${active}`);
      element?.scrollIntoView?.({ block: "nearest" });
    }, [open, active, listboxId]);
  }
  function Select(props) {
    const {
      options,
      value,
      onChange,
      name,
      disabled,
      openOnMount,
      onCancel,
      onLeave
    } = props;
    const listbox = useSelectListbox(
      options,
      value,
      onChange,
      openOnMount ?? false,
      onCancel,
      onLeave
    );
    const reduced = usePrefersReducedMotion();
    return /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(SelectTrigger, { field: props, listbox, animate: !reduced }), name !== void 0 && /* @__PURE__ */ React.createElement("input", { type: "hidden", name, value, disabled }), listbox.open && listbox.frame ? (0, import_react_dom2.createPortal)(
      /* @__PURE__ */ React.createElement(
        SelectPopup,
        {
          options,
          value,
          frame: listbox.frame,
          listbox,
          animate: !reduced
        }
      ),
      document.body
    ) : null);
  }
  function SelectTrigger({
    field,
    listbox,
    animate
  }) {
    const { open, active } = listbox;
    const selected = field.options.find((option) => option.value === field.value);
    const face = selected?.label ?? field.placeholder ?? "\xA0";
    return /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        ref: listbox.trigger,
        id: field.id,
        className: ["input", "select-control", field.className ?? ""].filter(Boolean).join(" "),
        "data-motion": animate ? "in" : "none",
        role: "combobox",
        "aria-expanded": open,
        "aria-haspopup": "listbox",
        "aria-controls": open ? listbox.listboxId : void 0,
        "aria-activedescendant": open && active !== -1 ? listbox.optionDomId(active) : void 0,
        "aria-label": field["aria-label"],
        "aria-labelledby": field["aria-labelledby"],
        "aria-describedby": field["aria-describedby"],
        "aria-invalid": field["aria-invalid"],
        "aria-required": field.required,
        disabled: field.disabled,
        onClick: listbox.onTriggerClick,
        onKeyDown: listbox.onKeyDown
      },
      /* @__PURE__ */ React.createElement(
        "span",
        {
          className: selected ? "select-face" : "select-face select-face-placeholder"
        },
        face
      ),
      /* @__PURE__ */ React.createElement(ChevronDown, { className: "select-chevron", size: 16, "aria-hidden": "true" })
    );
  }
  function SelectPopup({
    options,
    value,
    frame,
    listbox,
    animate
  }) {
    return /* @__PURE__ */ React.createElement(
      "div",
      {
        ref: listbox.popup,
        className: "select-popup",
        "data-motion": animate ? "in" : "none",
        "data-above": frame.above ? "true" : void 0,
        style: {
          left: frame.left,
          top: frame.top,
          bottom: frame.bottom,
          width: frame.width,
          maxHeight: frame.maxHeight
        }
      },
      /* @__PURE__ */ React.createElement("div", { className: "select-list", id: listbox.listboxId, role: "listbox" }, options.map((option, index) => (
        // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard path is the combobox trigger's own keydown handling
        // biome-ignore lint/a11y/useFocusableInteractive: an option in an aria-activedescendant listbox must NOT be focusable — focus stays on the combobox, which is what makes typeahead and Escape work
        /* @__PURE__ */ React.createElement(
          "div",
          {
            key: option.value,
            id: listbox.optionDomId(index),
            role: "option",
            "aria-selected": option.value === value,
            "aria-disabled": option.disabled,
            className: [
              "select-option",
              index === listbox.active ? "is-active" : "",
              option.disabled ? "is-disabled" : ""
            ].filter(Boolean).join(" "),
            onClick: option.disabled ? void 0 : () => listbox.pick(index),
            onMouseEnter: option.disabled ? void 0 : () => listbox.hover(index)
          },
          /* @__PURE__ */ React.createElement("span", { className: "select-option-label" }, option.label),
          option.value === value && /* @__PURE__ */ React.createElement(Check, { className: "select-option-check", size: 14, "aria-hidden": true })
        )
      )))
    );
  }

  // frontend/src/design-system/inlinechoice.tsx
  function InlineChoice({
    label,
    hideLabel,
    value,
    options,
    canEdit,
    readOnlyReason,
    render,
    onSave
  }) {
    const t = useT();
    const [editing, setEditing] = (0, import_react13.useState)(false);
    const [pending, setPending] = (0, import_react13.useState)(null);
    const [saving, setSaving] = (0, import_react13.useState)(false);
    const [failure, setFailure] = (0, import_react13.useState)(null);
    const container = (0, import_react13.useRef)(null);
    const trigger = (0, import_react13.useRef)(null);
    const restoreFocus = (0, import_react13.useRef)(false);
    const fieldId = (0, import_react13.useId)();
    const errorId = (0, import_react13.useId)();
    const close = () => {
      setEditing(false);
      setPending(null);
      setFailure(null);
    };
    const revert = () => {
      restoreFocus.current = true;
      close();
    };
    (0, import_react13.useEffect)(() => {
      if (!editing && restoreFocus.current) {
        restoreFocus.current = false;
        trigger.current?.focus();
      }
    }, [editing]);
    if (!canEdit || !editing) {
      return /* @__PURE__ */ React.createElement("span", null, !hideLabel && /* @__PURE__ */ React.createElement(React.Fragment, null, label, ": "), canEdit ? /* @__PURE__ */ React.createElement(
        "button",
        {
          ref: trigger,
          type: "button",
          className: "inline-editable inline-editable-choice",
          "aria-label": t("inlineChoice.change", { field: label }),
          title: t("inlineChoice.change", { field: label }),
          onClick: () => {
            setPending(value);
            setFailure(null);
            setEditing(true);
          }
        },
        render(value),
        /* @__PURE__ */ React.createElement(
          ChevronDown,
          {
            className: "inline-editable-caret",
            size: 12,
            "aria-hidden": "true"
          }
        )
      ) : /* @__PURE__ */ React.createElement("span", { title: readOnlyReason }, render(value)));
    }
    const chosen = pending ?? value;
    const commit = async (next) => {
      if (next === value) {
        restoreFocus.current = true;
        setEditing(false);
        return;
      }
      setSaving(true);
      setFailure(null);
      try {
        await onSave(next);
        restoreFocus.current = true;
        setEditing(false);
      } catch (err) {
        setFailure(err instanceof Error ? err.message : String(err));
      } finally {
        setSaving(false);
      }
    };
    return (
      // Escape only reaches this handler once the popup itself is closed — an
      // OPEN popup's own keydown claims and stops the Escape press, which is
      // exactly the case (a picker left open on a failed save) that this
      // control has no other way to back out of.
      // biome-ignore lint/a11y/noStaticElementInteractions: keydown here only ever catches an Escape the Select below already declined to claim; the interactive element is that Select's own trigger.
      /* @__PURE__ */ React.createElement(
        "span",
        {
          ref: container,
          onKeyDown: (event) => {
            if (event.key === "Escape") {
              revert();
            }
          }
        },
        /* @__PURE__ */ React.createElement("label", { className: hideLabel ? "sr-only" : void 0, htmlFor: fieldId }, label, !hideLabel && ": "),
        /* @__PURE__ */ React.createElement(
          Select,
          {
            id: fieldId,
            value: chosen,
            options,
            disabled: saving,
            "aria-invalid": failure ? true : void 0,
            "aria-describedby": failure ? errorId : void 0,
            openOnMount: true,
            onCancel: revert,
            onLeave: close,
            onChange: (next) => {
              setPending(next);
              void commit(next);
            }
          }
        ),
        failure && /* @__PURE__ */ React.createElement("span", { id: errorId, role: "alert", className: "form-error" }, failure)
      )
    );
  }
  function InlineText({
    label,
    value,
    placeholder,
    maxLength,
    canEdit,
    readOnlyReason,
    onSave
  }) {
    const t = useT();
    const [editing, setEditing] = (0, import_react13.useState)(false);
    const [draft, setDraft] = (0, import_react13.useState)(value);
    const [saving, setSaving] = (0, import_react13.useState)(false);
    const [failure, setFailure] = (0, import_react13.useState)(null);
    const cancelling = (0, import_react13.useRef)(false);
    const fieldId = (0, import_react13.useId)();
    const errorId = (0, import_react13.useId)();
    if (!canEdit || !editing) {
      const shown = value || placeholder;
      if (!canEdit) {
        return /* @__PURE__ */ React.createElement("span", { className: "inlinetext", title: readOnlyReason }, value || t("field.unset"));
      }
      return /* @__PURE__ */ React.createElement(
        "button",
        {
          type: "button",
          className: "inline-editable",
          "data-empty": value ? void 0 : "true",
          "aria-label": t("inlineChoice.change", { field: label }),
          title: t("inlineChoice.change", { field: label }),
          onClick: () => {
            setDraft(value);
            setFailure(null);
            cancelling.current = false;
            setEditing(true);
          }
        },
        shown
      );
    }
    const commit = async () => {
      if (saving) {
        return;
      }
      const next = draft.trim();
      if (next === value) {
        setEditing(false);
        return;
      }
      setSaving(true);
      setFailure(null);
      try {
        await onSave(next);
        setEditing(false);
      } catch (err) {
        setFailure(err instanceof Error ? err.message : String(err));
      } finally {
        setSaving(false);
      }
    };
    return /* @__PURE__ */ React.createElement("span", { className: "inlinetext-edit" }, /* @__PURE__ */ React.createElement("label", { className: "sr-only", htmlFor: fieldId }, label), /* @__PURE__ */ React.createElement(
      TextInput,
      {
        id: fieldId,
        value: draft,
        maxLength,
        disabled: saving,
        "aria-invalid": failure ? true : void 0,
        "aria-describedby": failure ? errorId : void 0,
        onChange: (event) => setDraft(event.target.value),
        onKeyDown: (event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            void commit();
          }
          if (event.key === "Escape") {
            cancelling.current = true;
            setDraft(value);
            setEditing(false);
          }
        },
        onBlur: () => {
          if (cancelling.current) {
            cancelling.current = false;
            return;
          }
          void commit();
        }
      }
    ), failure && /* @__PURE__ */ React.createElement("span", { id: errorId, role: "alert", className: "form-error" }, failure));
  }

  // frontend/src/design-system/listsurface.tsx
  init_define_import_meta_env();
  var import_react14 = __toESM(require_react_shim(), 1);
  var FILTER_SEARCH_DEBOUNCE_MS = 250;
  var EMPTY_FILTERS = {};
  function ListSurface({
    views = [],
    activeView = 0,
    onViewChange,
    count,
    action,
    caption,
    note,
    search,
    chips = [],
    chosen = EMPTY_FILTERS,
    onChipChange,
    archived,
    tools,
    children,
    footer
  }) {
    const [openMenu, setOpenMenu] = (0, import_react14.useState)(null);
    useCloseOnOutsideClick(() => setOpenMenu(null));
    useCloseOnEscape(openMenu, () => setOpenMenu(null));
    return /* @__PURE__ */ React.createElement("div", { className: "lt" }, /* @__PURE__ */ React.createElement("div", { className: "lt-head" }, views.length > 0 && /* @__PURE__ */ React.createElement("div", { className: "lt-views" }, views.map((view, index) => /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        key: view.label,
        className: `lt-vtab${index === activeView ? " on" : ""}`,
        "aria-pressed": index === activeView,
        onClick: () => onViewChange?.(index)
      },
      view.label
    ))), /* @__PURE__ */ React.createElement("span", { className: "lt-count" }, count), action), caption && /* @__PURE__ */ React.createElement("p", { className: "lt-caption" }, caption), /* @__PURE__ */ React.createElement(
      Toolbar,
      {
        search,
        chips,
        chosen,
        onChipChange,
        note,
        archived,
        tools,
        openMenu,
        setOpenMenu
      }
    ), children, footer);
  }
  function FilterValueList({
    chip,
    value,
    onPick
  }) {
    return /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: `lt-mi${value ? "" : " on"}`,
        "aria-pressed": !value,
        onClick: () => onPick("", chip.allLabel)
      },
      /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })),
      chip.allLabel
    ), chip.options.map((option) => /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        key: option.value,
        className: `lt-mi${option.value === value ? " on" : ""}`,
        "aria-pressed": option.value === value,
        onClick: () => onPick(option.value, option.label)
      },
      /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })),
      option.label
    )));
  }
  function AsyncFilterValueList({
    chip,
    value,
    onPick
  }) {
    const t = useT();
    const [query, setQuery] = (0, import_react14.useState)("");
    const [results, setResults] = (0, import_react14.useState)([]);
    const [pending, setPending] = (0, import_react14.useState)(false);
    const [failed, setFailed] = (0, import_react14.useState)(false);
    const search = chip.search;
    (0, import_react14.useEffect)(() => {
      if (!search) {
        return;
      }
      if (!query) {
        setResults([]);
        setPending(false);
        setFailed(false);
        return;
      }
      let cancelled = false;
      setPending(true);
      const timer = setTimeout(() => {
        search(query).then((next) => {
          if (cancelled) {
            return;
          }
          setResults(next);
          setFailed(false);
          setPending(false);
        }).catch(() => {
          if (cancelled) {
            return;
          }
          setFailed(true);
          setPending(false);
        });
      }, FILTER_SEARCH_DEBOUNCE_MS);
      return () => {
        cancelled = true;
        clearTimeout(timer);
      };
    }, [query, search]);
    if (!search) {
      return null;
    }
    return /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: `lt-mi${value ? "" : " on"}`,
        "aria-pressed": !value,
        onClick: () => onPick("", chip.allLabel)
      },
      /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })),
      chip.allLabel
    ), /* @__PURE__ */ React.createElement("label", { className: "lt-fsearch" }, /* @__PURE__ */ React.createElement("span", { className: "sr-only" }, t("table.filterValueSearch", { filter: chip.label })), /* @__PURE__ */ React.createElement(
      "input",
      {
        className: "lt-fsearch-input",
        value: query,
        placeholder: t("table.filterValueSearch", { filter: chip.label }),
        onChange: (event) => setQuery(event.target.value)
      }
    )), !query && /* @__PURE__ */ React.createElement("p", { className: "lt-fvalue-status" }, t("table.filterTypeToSearch")), query && pending && /* @__PURE__ */ React.createElement("p", { className: "lt-fvalue-status" }, t("table.filterSearching")), query && failed && /* @__PURE__ */ React.createElement("p", { className: "lt-fvalue-status error" }, t("table.filterSearchFailed")), query && !pending && !failed && results.length === 0 && /* @__PURE__ */ React.createElement("p", { className: "lt-fvalue-status" }, t("table.filterNoMatches")), results.map((option) => /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        key: option.value,
        className: `lt-mi${option.value === value ? " on" : ""}`,
        "aria-pressed": option.value === value,
        onClick: () => onPick(option.value, option.label)
      },
      /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })),
      option.label
    )));
  }
  function ChipValueList({
    chip,
    value,
    onPick
  }) {
    return chip.search ? /* @__PURE__ */ React.createElement(AsyncFilterValueList, { chip, value, onPick }) : /* @__PURE__ */ React.createElement(FilterValueList, { chip, value, onPick });
  }
  function FilterMenu({
    chips,
    chosen,
    onChipChange,
    onRemember,
    open,
    onToggle,
    hasApplied
  }) {
    const t = useT();
    const [attributeKey, setAttributeKey] = (0, import_react14.useState)(null);
    const [query, setQuery] = (0, import_react14.useState)("");
    (0, import_react14.useEffect)(() => {
      if (!open) {
        setAttributeKey(null);
        setQuery("");
      }
    }, [open]);
    const addable = chips.filter((chip) => !chosen[chip.key]);
    const attribute = addable.find((chip) => chip.key === attributeKey);
    const narrowed = addable.filter(
      (chip) => chip.label.toLowerCase().includes(query.toLowerCase())
    );
    return /* @__PURE__ */ React.createElement("span", { className: "lt-menu-wrap" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "lt-btn",
        "aria-expanded": open,
        "aria-label": hasApplied ? t("table.addFilter") : void 0,
        onClick: onToggle
      },
      hasApplied ? /* @__PURE__ */ React.createElement(Plus, { size: 13, strokeWidth: 1.8, "aria-hidden": "true" }) : /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(Funnel, { size: 13, strokeWidth: 1.6, "aria-hidden": "true" }), t("table.filter"))
    ), /* @__PURE__ */ React.createElement(Menu, { open, head: attribute ? attribute.label : t("table.filter") }, attribute ? /* @__PURE__ */ React.createElement(
      ChipValueList,
      {
        chip: attribute,
        value: chosen[attribute.key] ?? "",
        onPick: (value, label) => {
          onRemember(attribute.key, value, label);
          onChipChange?.(attribute.key, value);
          onToggle();
        }
      }
    ) : /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement("label", { className: "lt-fsearch" }, /* @__PURE__ */ React.createElement("span", { className: "sr-only" }, t("table.filterSearch")), /* @__PURE__ */ React.createElement(
      "input",
      {
        className: "lt-fsearch-input",
        value: query,
        placeholder: t("table.filterSearch"),
        onChange: (event) => setQuery(event.target.value)
      }
    )), narrowed.map((chip) => /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        key: chip.key,
        className: "lt-mi",
        onClick: () => setAttributeKey(chip.key)
      },
      chip.label
    )))));
  }
  function FilterConditionMenu({
    open,
    onToggle
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("span", { className: "lt-menu-wrap" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "lt-frow-seg",
        "aria-expanded": open,
        onClick: onToggle
      },
      t("table.filterIs")
    ), /* @__PURE__ */ React.createElement(Menu, { open, head: t("table.filterCondition") }, /* @__PURE__ */ React.createElement("button", { type: "button", className: "lt-mi on", onClick: onToggle }, /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })), t("table.filterIs"))));
  }
  function isFilterRowSegment(value) {
    return value === "cond" || value === "value" || value === "menu";
  }
  function openRowSegment(openMenu, key) {
    const prefix = `row:${key}:`;
    if (!openMenu?.startsWith(prefix)) {
      return null;
    }
    const segment = openMenu.slice(prefix.length);
    return isFilterRowSegment(segment) ? segment : null;
  }
  function FilterRow({
    chip,
    value,
    pickedLabel,
    openSegment,
    onToggleSegment,
    onPick,
    onDelete
  }) {
    const t = useT();
    const active = chip.options.find((option) => option.value === value);
    const valueLabel = active?.label ?? pickedLabel ?? value;
    return /* @__PURE__ */ React.createElement("fieldset", { className: "lt-frow", "aria-label": `${chip.label}: ${valueLabel}` }, /* @__PURE__ */ React.createElement("span", { className: "lt-frow-attr" }, chip.label), /* @__PURE__ */ React.createElement(
      FilterConditionMenu,
      {
        open: openSegment === "cond",
        onToggle: () => onToggleSegment("cond")
      }
    ), /* @__PURE__ */ React.createElement("span", { className: "lt-menu-wrap" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "lt-frow-seg lt-frow-value",
        "aria-expanded": openSegment === "value",
        onClick: () => onToggleSegment("value")
      },
      valueLabel
    ), /* @__PURE__ */ React.createElement(Menu, { open: openSegment === "value", head: chip.label }, /* @__PURE__ */ React.createElement(ChipValueList, { chip, value, onPick }))), /* @__PURE__ */ React.createElement("span", { className: "lt-menu-wrap" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "lt-frow-more",
        "aria-label": t("table.filterMore", { filter: chip.label }),
        "aria-expanded": openSegment === "menu",
        onClick: () => onToggleSegment("menu")
      },
      /* @__PURE__ */ React.createElement(EllipsisVertical, { size: 14, strokeWidth: 1.8, "aria-hidden": "true" })
    ), /* @__PURE__ */ React.createElement(Menu, { open: openSegment === "menu", head: chip.label, align: "right" }, /* @__PURE__ */ React.createElement("button", { type: "button", className: "lt-mi", onClick: onDelete }, t("table.deleteFilter")))));
  }
  function Menu({
    open,
    head,
    align = "left",
    children
  }) {
    return (
      // A fieldset because that is what this is: a set of controls that belong
      // together. Named with it, so both a screen reader and a test can say
      // which menu — and which step of it — they are in.
      /* @__PURE__ */ React.createElement(
        "fieldset",
        {
          className: `lt-menu${open ? " open" : ""}${align === "right" ? " right" : ""}`,
          inert: !open,
          "aria-label": head
        },
        /* @__PURE__ */ React.createElement("div", { className: "lt-mhead" }, head),
        children
      )
    );
  }
  function useCloseOnEscape(openKey, close) {
    const latest = (0, import_react14.useRef)(close);
    latest.current = close;
    const opener = (0, import_react14.useRef)(null);
    (0, import_react14.useEffect)(() => {
      if (openKey === null) {
        return;
      }
      opener.current = document.activeElement;
      const onKey = (event) => {
        if (event.key !== "Escape") {
          return;
        }
        latest.current();
        const back = opener.current;
        if (back instanceof HTMLElement && back.isConnected) {
          back.focus();
        }
      };
      document.addEventListener("keydown", onKey);
      return () => document.removeEventListener("keydown", onKey);
    }, [openKey]);
  }
  function useCloseOnOutsideClick(close) {
    const latest = (0, import_react14.useRef)(close);
    latest.current = close;
    (0, import_react14.useEffect)(() => {
      const onClick = (event) => {
        const target = event.target;
        if (!(target instanceof Element)) {
          return;
        }
        if (!target.isConnected) {
          return;
        }
        if (!target.closest(".lt-menu-wrap, .lt-menu")) {
          latest.current();
        }
      };
      document.addEventListener("click", onClick);
      return () => document.removeEventListener("click", onClick);
    }, []);
  }
  function CountLine({
    unit,
    first,
    last,
    total,
    more = false,
    sortedBy
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement(React.Fragment, null, total === 0 && t("table.none", { unit }), total > 0 && (more ? t("table.rangeLoaded", { first, last, count: total, unit }) : t("table.range", { first, last, count: total, unit })), sortedBy && `, ${t("table.sortedBy", { column: sortedBy })}`);
  }
  function Toolbar({
    search,
    chips,
    chosen,
    onChipChange,
    note,
    archived,
    tools,
    openMenu,
    setOpenMenu
  }) {
    const t = useT();
    const applied = chips.filter((chip) => chosen[chip.key]);
    const [picked, setPicked] = (0, import_react14.useState)({});
    const labelFor = (key, value) => {
      const remembered = picked[key];
      return remembered && remembered[0] === value ? remembered[1] : void 0;
    };
    const remember = (key, value, label) => setPicked((prev) => ({ ...prev, [key]: [value, label] }));
    return /* @__PURE__ */ React.createElement("div", { className: "lt-tools" }, search && /* @__PURE__ */ React.createElement("label", { className: "lt-search" }, /* @__PURE__ */ React.createElement(Search, { size: 13, strokeWidth: 1.6, "aria-hidden": "true" }), /* @__PURE__ */ React.createElement("span", { className: "sr-only" }, t("list.search")), /* @__PURE__ */ React.createElement(
      "input",
      {
        type: "search",
        className: "lt-search-input",
        value: search.value,
        placeholder: t("list.search"),
        onChange: (event) => search.onChange(event.target.value)
      }
    )), applied.map((chip) => /* @__PURE__ */ React.createElement(
      FilterRow,
      {
        key: chip.key,
        chip,
        value: chosen[chip.key] ?? "",
        pickedLabel: labelFor(chip.key, chosen[chip.key] ?? ""),
        openSegment: openRowSegment(openMenu, chip.key),
        onToggleSegment: (next) => {
          const key = `row:${chip.key}:${next}`;
          setOpenMenu(openMenu === key ? null : key);
        },
        onPick: (value, label) => {
          remember(chip.key, value, label);
          onChipChange?.(chip.key, value);
          setOpenMenu(null);
        },
        onDelete: () => {
          onChipChange?.(chip.key, "");
          setOpenMenu(null);
        }
      }
    )), chips.length > 0 && /* @__PURE__ */ React.createElement(
      FilterMenu,
      {
        chips,
        chosen,
        onChipChange,
        onRemember: remember,
        open: openMenu === "filter",
        onToggle: () => setOpenMenu(openMenu === "filter" ? null : "filter"),
        hasApplied: applied.length > 0
      }
    ), note && /* @__PURE__ */ React.createElement("span", { className: "lt-note" }, note), /* @__PURE__ */ React.createElement("span", { className: "lt-spacer" }), archived && /* @__PURE__ */ React.createElement("label", { className: "lt-toggle" }, /* @__PURE__ */ React.createElement(
      "input",
      {
        type: "checkbox",
        checked: archived.checked,
        onChange: (event) => archived.onChange(event.target.checked)
      }
    ), t("list.showArchived")), tools);
  }

  // frontend/src/design-system/listtable.tsx
  init_define_import_meta_env();
  var import_react15 = __toESM(require_react_shim(), 1);
  var PAGE_SIZES = [25, 50];
  var MIN_COLUMN_WIDTH = 72;
  var COLUMN_SIZES = {
    identity: { share: 2.4, min: 200 },
    numeric: { share: 0.9, min: 110 },
    standard: { share: 1.3, min: 130 }
  };
  function sizeOf(column) {
    if (column.fixed) {
      return COLUMN_SIZES.identity;
    }
    return column.numeric ? COLUMN_SIZES.numeric : COLUMN_SIZES.standard;
  }
  var WIDTHS_PREFIX = "margince.table.widths.v2.";
  function readWidths(key) {
    if (!key) {
      return {};
    }
    try {
      const raw = localStorage.getItem(WIDTHS_PREFIX + key);
      if (!raw) {
        return {};
      }
      const parsed = JSON.parse(raw);
      if (typeof parsed !== "object" || parsed === null) {
        return {};
      }
      return Object.fromEntries(
        Object.entries(parsed).filter(
          (entry) => typeof entry[1] === "number" && Number.isFinite(entry[1])
        )
      );
    } catch {
      return {};
    }
  }
  function writeWidths(key, widths) {
    if (!key) {
      return;
    }
    try {
      localStorage.setItem(WIDTHS_PREFIX + key, JSON.stringify(widths));
    } catch {
    }
  }
  var PLACEHOLDER_ROWS = [0, 1, 2, 3, 4];
  var EMPTY_FILTERS2 = {};
  function sortState(column, value) {
    if (!column.sort) {
      return null;
    }
    if (value === column.sort) {
      return "asc";
    }
    return value === `-${column.sort}` ? "desc" : null;
  }
  function ListTable({
    rows,
    columns,
    rowKey,
    onRowClick,
    rowHref,
    unit,
    emptyNote,
    search,
    sort,
    chips = [],
    chosen = EMPTY_FILTERS2,
    onChipChange,
    archived,
    views = [],
    activeView = 0,
    onViewChange,
    action,
    caption,
    note,
    footer,
    hasMore = false,
    onLoadMore,
    pending = false,
    problem,
    widthsKey,
    tools
  }) {
    const t = useT();
    const [hidden, setHidden] = (0, import_react15.useState)(/* @__PURE__ */ new Set());
    const [dense, setDense] = (0, import_react15.useState)(false);
    const [columnsOpen, setColumnsOpen] = (0, import_react15.useState)(false);
    const [widths, setWidths] = (0, import_react15.useState)(
      () => readWidths(widthsKey)
    );
    const live = (0, import_react15.useRef)(widths);
    const applyWidths = (next) => {
      live.current = next;
      setWidths(next);
    };
    const [page, setPage] = (0, import_react15.useState)(1);
    const [perPage, setPerPage] = (0, import_react15.useState)(PAGE_SIZES[0]);
    const scroller = (0, import_react15.useRef)(null);
    const head = (0, import_react15.useRef)(null);
    const [shifted, setShifted] = (0, import_react15.useState)(false);
    useCloseOnOutsideClick(() => setColumnsOpen(false));
    useCloseOnEscape(columnsOpen ? "columns" : null, () => setColumnsOpen(false));
    const lastPage = Math.max(1, Math.ceil(rows.length / perPage));
    const current = Math.min(page, lastPage);
    const from = (current - 1) * perPage;
    const pageRows = rows.slice(from, from + perPage);
    const shown = columns.filter((column) => !hidden.has(column.key));
    const shares = shown.reduce(
      (total, column) => total + (widths[column.key] ? 0 : sizeOf(column).share),
      0
    );
    const claimed = shown.reduce(
      (total, column) => total + (widths[column.key] ?? 0),
      0
    );
    const widthOf = (column) => {
      const resized = widths[column.key];
      if (resized) {
        return `${resized}px`;
      }
      if (shares <= 0) {
        return void 0;
      }
      const portion = sizeOf(column).share / shares;
      return `calc((100% - ${claimed}px) * ${portion})`;
    };
    const floor = shown.reduce(
      (total, column) => total + (widths[column.key] ?? sizeOf(column).min),
      0
    );
    const measured = () => {
      const cells = head.current?.tHead?.rows[0]?.cells;
      if (!cells) {
        return {};
      }
      return Object.fromEntries(
        shown.map((column, index) => [
          column.key,
          Math.round(cells[index]?.getBoundingClientRect().width ?? 0)
        ])
      );
    };
    const slack = shares === 0 ? void 0 : "0px";
    const sorted = sort ? columns.find((column) => sortState(column, sort.value) !== null) : void 0;
    const optional = columns.filter((column) => !column.fixed);
    const filtered = Boolean(search?.value) || Object.values(chosen).some(Boolean);
    (0, import_react15.useEffect)(
      () => setPage(1),
      [
        search?.value,
        chosen,
        activeView,
        perPage,
        sort?.value,
        archived?.checked
      ]
    );
    (0, import_react15.useEffect)(() => {
      const body = scroller.current;
      if (!body) {
        return;
      }
      const measure = () => {
        const frozen2 = body.querySelector("thead .lt-identity");
        const width = frozen2 ? frozen2.getBoundingClientRect().width : 0;
        body.style.setProperty("--lt-freeze", `${Math.round(width)}px`);
        body.style.setProperty("--lt-body", `${body.clientHeight}px`);
      };
      measure();
      if (typeof ResizeObserver === "undefined") {
        return;
      }
      const observer = new ResizeObserver(measure);
      observer.observe(body);
      const frozen = body.querySelector("thead .lt-identity");
      if (frozen) {
        observer.observe(frozen);
      }
      return () => observer.disconnect();
    }, [shown.length, dense]);
    const goto = (to) => {
      if (to > lastPage && hasMore) {
        onLoadMore?.();
      }
      setPage(Math.max(1, to));
      if (scroller.current) {
        scroller.current.scrollTop = 0;
      }
    };
    const clearAll = () => {
      search?.onChange("");
      for (const key of /* @__PURE__ */ new Set([
        ...chips.map((chip) => chip.key),
        ...Object.keys(chosen)
      ])) {
        onChipChange?.(key, "");
      }
      onViewChange?.(0);
    };
    const applyView = (index) => {
      onViewChange?.(index);
      const view = views[index];
      if (sort) {
        sort.onChange(view?.sort ?? "");
      }
      const keys = /* @__PURE__ */ new Set([
        ...chips.map((chip) => chip.key),
        ...Object.keys(chosen),
        ...Object.keys(view?.filters ?? {})
      ]);
      for (const key of keys) {
        onChipChange?.(key, view?.filters?.[key] ?? "");
      }
    };
    return /* @__PURE__ */ React.createElement(
      ListSurface,
      {
        views,
        activeView,
        onViewChange: applyView,
        count: !pending && /* @__PURE__ */ React.createElement(
          CountLine,
          {
            unit,
            first: from + 1,
            last: from + pageRows.length,
            total: rows.length,
            more: hasMore,
            sortedBy: sorted?.header
          }
        ),
        action,
        caption,
        note,
        search,
        chips,
        chosen,
        onChipChange,
        archived,
        tools: /* @__PURE__ */ React.createElement(React.Fragment, null, tools, /* @__PURE__ */ React.createElement(
          TableTools,
          {
            optional,
            hidden,
            onToggleColumn: (key) => setHidden((prev) => {
              const next = new Set(prev);
              if (next.has(key)) {
                next.delete(key);
              } else {
                next.add(key);
              }
              return next;
            }),
            dense,
            onDense: () => setDense(!dense),
            open: columnsOpen,
            setOpen: setColumnsOpen
          }
        )),
        footer: /* @__PURE__ */ React.createElement(React.Fragment, null, footer && /* @__PURE__ */ React.createElement("div", { className: "lt-agg" }, footer), /* @__PURE__ */ React.createElement(
          Pager,
          {
            current,
            lastPage,
            hasMore,
            perPage,
            onGoto: goto,
            onPerPage: setPerPage
          }
        ))
      },
      /* @__PURE__ */ React.createElement(
        "div",
        {
          className: `lt-scroll${shifted ? " shifted" : ""}`,
          ref: scroller,
          onScroll: (event) => {
            const next = event.currentTarget.scrollLeft > 0;
            if (next !== shifted) {
              setShifted(next);
            }
          }
        },
        /* @__PURE__ */ React.createElement("div", { className: "lt-freeze", "aria-hidden": "true" }),
        /* @__PURE__ */ React.createElement(
          "table",
          {
            ref: head,
            className: `lt-table${dense ? " dense" : ""}`,
            role: "table",
            style: { "--lt-floor": `${floor}px` }
          },
          /* @__PURE__ */ React.createElement("colgroup", null, shown.map((column) => /* @__PURE__ */ React.createElement("col", { key: column.key, style: { width: widthOf(column) } })), /* @__PURE__ */ React.createElement("col", { style: { width: slack } })),
          /* @__PURE__ */ React.createElement("thead", { role: "rowgroup" }, /* @__PURE__ */ React.createElement("tr", { role: "row" }, shown.map((column) => /* @__PURE__ */ React.createElement(
            HeaderCell,
            {
              key: column.key,
              column,
              sort,
              state: sort ? sortState(column, sort.value) : null,
              className: cellClass(column),
              onResizeStart: () => applyWidths({ ...measured(), ...live.current }),
              onResize: (key, width) => applyWidths({ ...live.current, [key]: width }),
              onResizeEnd: () => writeWidths(widthsKey, live.current)
            }
          )), /* @__PURE__ */ React.createElement("td", { className: "lt-slack", "aria-hidden": "true" }))),
          /* @__PURE__ */ React.createElement("tbody", { role: "rowgroup" }, pending && PLACEHOLDER_ROWS.map((placeholder) => /* @__PURE__ */ React.createElement("tr", { key: placeholder, className: "lt-loading", role: "row" }, shown.map((column) => /* @__PURE__ */ React.createElement("td", { key: column.key, role: "cell" }, /* @__PURE__ */ React.createElement("span", { className: "lt-bone" }))), /* @__PURE__ */ React.createElement("td", { className: "lt-slack", "aria-hidden": "true" }))), !pending && pageRows.map((row) => /* @__PURE__ */ React.createElement(
            "tr",
            {
              key: rowKey(row),
              role: "row",
              className: onRowClick ? "lt-rowlink" : void 0,
              onClick: onRowClick ? () => onRowClick(row) : void 0
            },
            shown.map((column) => /* @__PURE__ */ React.createElement(
              "td",
              {
                key: column.key,
                role: "cell",
                className: cellClass(column),
                "data-label": column.fixed ? void 0 : column.header
              },
              column.fixed && rowHref ? (
                // The identity cell is a real link, so the row can be
                // opened the ways a link can: a new tab, a new window,
                // a bookmark, or the keyboard. Only the default click
                // is stopped from reaching the row's own handler —
                // preventing the anchor instead would navigate the
                // current page while the new tab opens too.
                /* @__PURE__ */ React.createElement(
                  "a",
                  {
                    className: "lt-cellink",
                    href: rowHref(row),
                    onClick: (event) => event.stopPropagation()
                  },
                  column.cell(row)
                )
              ) : column.cell(row)
            )),
            /* @__PURE__ */ React.createElement("td", { className: "lt-slack", "aria-hidden": "true" })
          )), !pending && problem && /* @__PURE__ */ React.createElement("tr", { className: "lt-empty", role: "row" }, /* @__PURE__ */ React.createElement("td", { colSpan: shown.length + 1, role: "cell" }, problem)), !pending && !problem && rows.length === 0 && /* @__PURE__ */ React.createElement("tr", { className: "lt-empty", role: "row" }, /* @__PURE__ */ React.createElement("td", { colSpan: shown.length + 1, role: "cell" }, filtered ? /* @__PURE__ */ React.createElement(React.Fragment, null, t("table.noMatches", { unit }), " ", /* @__PURE__ */ React.createElement(
            "button",
            {
              type: "button",
              className: "lt-linkish",
              onClick: clearAll
            },
            t("table.clearFilters")
          )) : /* @__PURE__ */ React.createElement(React.Fragment, null, t("table.none", { unit }), emptyNote && /* @__PURE__ */ React.createElement(
            "p",
            {
              className: "t-caption",
              style: { marginTop: "var(--space-2)" }
            },
            emptyNote
          )))))
        )
      )
    );
  }
  function cellClass(column) {
    const names = [
      column.numeric ? "lt-num" : "",
      column.fixed ? "lt-identity" : ""
    ].filter(Boolean);
    return names.length > 0 ? names.join(" ") : void 0;
  }
  function HeaderCell({
    column,
    sort,
    state,
    className,
    onResizeStart,
    onResize,
    onResizeEnd
  }) {
    const t = useT();
    const grip = /* @__PURE__ */ React.createElement(
      ResizeGrip,
      {
        onStart: onResizeStart,
        onResize: (next2) => onResize(column.key, next2),
        onEnd: onResizeEnd
      }
    );
    if (!column.sort || !sort) {
      return /* @__PURE__ */ React.createElement("th", { className, role: "columnheader" }, column.header, grip);
    }
    const field = column.sort;
    const next = state === "asc" ? `-${field}` : state === "desc" ? field : column.numeric ? `-${field}` : field;
    return /* @__PURE__ */ React.createElement(
      "th",
      {
        className,
        role: "columnheader",
        "aria-sort": state === "asc" ? "ascending" : state === "desc" ? "descending" : void 0
      },
      /* @__PURE__ */ React.createElement(
        "button",
        {
          type: "button",
          className: `lt-sort${state ? " on" : ""}`,
          "aria-label": t("table.sortBy", { column: column.header }),
          onClick: () => sort.onChange(next)
        },
        column.header,
        /* @__PURE__ */ React.createElement(
          ChevronDown,
          {
            size: 12,
            strokeWidth: 2,
            "aria-hidden": "true",
            className: `lt-arrow${state === "asc" ? " up" : ""}`
          }
        )
      ),
      grip
    );
  }
  function ResizeGrip({
    onStart,
    onResize,
    onEnd
  }) {
    const drag = (0, import_react15.useRef)(null);
    const self = (0, import_react15.useRef)(null);
    const cellWidth = (target) => target.closest("th")?.getBoundingClientRect().width ?? MIN_COLUMN_WIDTH;
    return /* @__PURE__ */ React.createElement(
      "span",
      {
        className: "lt-grip",
        ref: self,
        "aria-hidden": "true",
        onClick: (event) => event.stopPropagation(),
        onPointerDown: (event) => {
          event.stopPropagation();
          event.preventDefault();
          const target = event.currentTarget;
          target.setPointerCapture(event.pointerId);
          drag.current = {
            startX: event.clientX,
            startWidth: cellWidth(target)
          };
          onStart();
        },
        onPointerMove: (event) => {
          const from = drag.current;
          if (!from) {
            return;
          }
          onResize(
            Math.max(
              MIN_COLUMN_WIDTH,
              from.startWidth + event.clientX - from.startX
            )
          );
        },
        onPointerUp: (event) => {
          const dragging = drag.current !== null;
          drag.current = null;
          event.currentTarget.releasePointerCapture(event.pointerId);
          if (dragging) {
            onEnd();
          }
        }
      }
    );
  }
  function TableTools({
    optional,
    hidden,
    onToggleColumn,
    dense,
    onDense,
    open,
    setOpen
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement(React.Fragment, null, optional.length > 0 && /* @__PURE__ */ React.createElement("span", { className: "lt-menu-wrap" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "lt-btn",
        "aria-expanded": open,
        onClick: () => setOpen(!open)
      },
      /* @__PURE__ */ React.createElement(Columns3, { size: 13, strokeWidth: 1.5, "aria-hidden": "true" }),
      t("table.columns")
    ), /* @__PURE__ */ React.createElement(Menu, { open, head: t("table.shownColumns"), align: "right" }, optional.map((column) => /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        key: column.key,
        className: `lt-mi${hidden.has(column.key) ? "" : " on"}`,
        "aria-pressed": !hidden.has(column.key),
        onClick: () => onToggleColumn(column.key)
      },
      /* @__PURE__ */ React.createElement("span", { className: "lt-cb" }, /* @__PURE__ */ React.createElement(Check, { size: 10, strokeWidth: 3, "aria-hidden": "true" })),
      column.header
    )))), /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: `lt-btn${dense ? " on" : ""}`,
        "aria-pressed": dense,
        onClick: onDense
      },
      /* @__PURE__ */ React.createElement(Rows3, { size: 13, strokeWidth: 1.5, "aria-hidden": "true" }),
      t("table.compact")
    ));
  }
  function Pager({
    current,
    lastPage,
    hasMore,
    perPage,
    onGoto,
    onPerPage
  }) {
    const t = useT();
    return /* @__PURE__ */ React.createElement("div", { className: `lt-foot${lastPage === 1 && !hasMore ? " single" : ""}` }, /* @__PURE__ */ React.createElement("div", { className: "lt-pager" }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        disabled: current === 1,
        onClick: () => onGoto(current - 1)
      },
      t("table.prev")
    ), Array.from({ length: lastPage }, (_, index) => index + 1).map(
      (number) => /* @__PURE__ */ React.createElement(
        "button",
        {
          type: "button",
          key: number,
          className: number === current ? "on" : void 0,
          "aria-current": number === current ? "page" : void 0,
          onClick: () => onGoto(number)
        },
        number
      )
    ), /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        disabled: current === lastPage && !hasMore,
        onClick: () => onGoto(current + 1)
      },
      t("table.next")
    )), /* @__PURE__ */ React.createElement("span", { className: "lt-perpage" }, /* @__PURE__ */ React.createElement(
      Select,
      {
        "aria-label": t("table.rowsPerPage"),
        value: String(perPage),
        onChange: (next) => onPerPage(Number(next)),
        options: PAGE_SIZES.map((size) => ({
          value: String(size),
          label: t("table.perPage", { count: size })
        }))
      }
    )));
  }

  // frontend/src/design-system/logomark.tsx
  init_define_import_meta_env();
  function Logomark({ size = 19 }) {
    return /* @__PURE__ */ React.createElement(
      "svg",
      {
        viewBox: "0 0 299 230",
        width: size,
        height: size * 230 / 299,
        fill: "none",
        "aria-hidden": true,
        role: "presentation"
      },
      /* @__PURE__ */ React.createElement(
        "path",
        {
          d: "M141.688 223.911V212.017C141.688 210.362 142.722 209.259 143.239 208.914L160.821 191.849C166.613 186.47 172.198 193.4 172.198 197.02V223.911C172.198 228.048 168.061 229.427 165.993 229.599H147.376C143.239 229.599 141.86 225.807 141.688 223.911Z",
          fill: "currentColor",
          fillOpacity: ".55"
        }
      ),
      /* @__PURE__ */ React.createElement(
        "path",
        {
          d: "M191.312 223.907V164.954C191.312 163.299 192.347 162.196 192.864 161.852L210.446 144.786C216.238 139.408 221.823 146.338 221.823 149.957V223.907C221.823 228.044 217.686 229.423 215.618 229.595H197.001C192.864 229.595 191.485 225.803 191.312 223.907Z",
          fill: "currentColor",
          fillOpacity: ".8"
        }
      ),
      /* @__PURE__ */ React.createElement(
        "path",
        {
          d: "M241 223.886V112.704C241 111.049 242.034 109.946 242.551 109.602L260.134 92.5361C265.926 87.1579 271.511 94.0875 271.511 97.7074V223.886C271.511 228.023 267.374 229.402 265.305 229.574H246.688C242.551 229.574 241.172 225.782 241 223.886Z",
          fill: "currentColor",
          fillOpacity: ".55"
        }
      ),
      /* @__PURE__ */ React.createElement(
        "path",
        {
          d: "M0 29.4771V213.06C0 232.09 40.8535 237.882 40.8535 212.025V94.636C40.8535 90.9127 44.9906 91.5196 46.0249 92.5675C72.2263 119.114 125.974 173.344 131.352 177.895C136.73 182.445 142.556 179.791 144.797 177.895C187.202 135.49 272.219 50.3694 273.046 49.1283C273.874 47.8872 275.115 48.6112 275.632 49.1283C278.735 52.4035 285.147 59.0573 285.975 59.471C293.732 65.1595 298.386 59.6434 298.386 55.851V9.82615C298.386 0 286.492 0 280.803 0H235.296C228.573 0 228.573 8.27414 230.124 9.82554C233.917 13.9626 241.812 22.4436 243.053 23.271C244.294 24.0984 244.259 24.9948 244.087 25.3395C210.301 58.2637 144.797 116.356 142.729 118.424C140.66 120.493 138.419 119.286 137.557 118.424L31.028 16.0316C15.7209 0.724496 0 20.1688 0 29.4771Z",
          fill: "currentColor"
        }
      )
    );
  }

  // frontend/src/design-system/margince-core.tsx
  init_define_import_meta_env();

  // frontend/src/design-system/margince-core-feed.tsx
  init_define_import_meta_env();
  var MOTES = [
    { a: 18, d: 0.852, t: 4.6, dl: 0, s: 5, o: 0.9 },
    { a: 74, d: 0.73, t: 5.4, dl: 0.9, s: 3, o: 0.55 },
    { a: 129, d: 0.826, t: 4.2, dl: 2.1, s: 4, o: 0.8 },
    { a: 163, d: 0.687, t: 6.1, dl: 1.2, s: 3, o: 0.5 },
    { a: 207, d: 0.817, t: 4.9, dl: 3.4, s: 5, o: 0.85 },
    { a: 242, d: 0.765, t: 5.8, dl: 0.4, s: 4, o: 0.7 },
    { a: 286, d: 0.843, t: 4.4, dl: 2.7, s: 3, o: 0.55 },
    { a: 318, d: 0.713, t: 6.4, dl: 1.8, s: 5, o: 0.8 },
    { a: 341, d: 0.887, t: 5.1, dl: 3.9, s: 4, o: 0.75 },
    { a: 52, d: 0.861, t: 5.6, dl: 2.4, s: 3, o: 0.5 },
    { a: 98, d: 0.791, t: 4.8, dl: 4.3, s: 4, o: 0.7 },
    { a: 265, d: 0.748, t: 6.7, dl: 0.6, s: 3, o: 0.45 }
  ];
  function CoreFeed({ endAt = 0.32 }) {
    return /* @__PURE__ */ React.createElement("div", { className: "core-feed" }, MOTES.map((mote) => {
      const vars = {
        "--a": `${mote.a}deg`,
        "--d": `calc(var(--coreSize) * var(--coreFeedReach) * ${mote.d})`,
        "--t": `${mote.t}s`,
        "--dl": `${mote.dl}s`,
        "--s": `${mote.s}px`,
        "--o": mote.o,
        // Smaller than the orb's radius, so it vanishes inside the glass
        // rather than on its edge.
        "--e": `calc(var(--coreSize) * ${endAt})`
      };
      return /* @__PURE__ */ React.createElement("i", { key: `${mote.a}-${mote.dl}`, style: vars });
    }));
  }

  // frontend/src/design-system/margince-core-liquid.tsx
  init_define_import_meta_env();
  var import_react16 = __toESM(require_react_shim(), 1);

  // frontend/src/design-system/window-focus.ts
  init_define_import_meta_env();
  var WINDOW_BLURRED_ATTRIBUTE = "data-window-blurred";
  var focused = null;
  var listeners = /* @__PURE__ */ new Set();
  var holders = 0;
  function held() {
    return listeners.size + holders > 0;
  }
  function reflect() {
    const root = document.documentElement;
    if (focused === false) {
      root.setAttribute(WINDOW_BLURRED_ATTRIBUTE, "");
    } else {
      root.removeAttribute(WINDOW_BLURRED_ATTRIBUTE);
    }
  }
  function announce(next) {
    if (focused === next) {
      return;
    }
    focused = next;
    reflect();
    for (const listener of listeners) {
      listener(next);
    }
  }
  var onWindowFocus = () => announce(true);
  var onWindowBlur = () => announce(false);
  function attachIfFirst() {
    if (held()) {
      return;
    }
    focused = document.hasFocus();
    reflect();
    window.addEventListener("focus", onWindowFocus);
    window.addEventListener("blur", onWindowBlur);
  }
  function detachIfLast() {
    if (held()) {
      return;
    }
    window.removeEventListener("focus", onWindowFocus);
    window.removeEventListener("blur", onWindowBlur);
    focused = null;
    reflect();
  }
  function retainWindowFocusSignal() {
    attachIfFirst();
    holders += 1;
    return () => {
      holders -= 1;
      detachIfLast();
    };
  }
  function subscribeToWindowFocus(onChange) {
    attachIfFirst();
    listeners.add(onChange);
    onChange(isWindowFocused());
    return () => {
      listeners.delete(onChange);
      detachIfLast();
    };
  }
  function isWindowFocused() {
    return focused ?? document.hasFocus();
  }

  // frontend/src/design-system/margince-core-liquid.tsx
  var FRAGMENT_SHADER = `
precision highp float;
uniform vec2 uRes; uniform float uT;
uniform vec3 uTint; uniform float uTintMix;
float hash(vec3 p){ p=fract(p*0.3183099+vec3(.1,.2,.3)); p*=17.0; return fract(p.x*p.y*p.z*(p.x+p.y+p.z)); }
float noise(vec3 x){
  vec3 i=floor(x), f=fract(x); f=f*f*(3.-2.*f);
  return mix(
    mix(mix(hash(i),hash(i+vec3(1.,0.,0.)),f.x), mix(hash(i+vec3(0.,1.,0.)),hash(i+vec3(1.,1.,0.)),f.x), f.y),
    mix(mix(hash(i+vec3(0.,0.,1.)),hash(i+vec3(1.,0.,1.)),f.x), mix(hash(i+vec3(0.,1.,1.)),hash(i+vec3(1.,1.,1.)),f.x), f.y), f.z);
}
float fbm(vec3 p){ float v=0., a=.5; for(int i=0;i<3;i++){ v+=a*noise(p); p=p*2.03+vec3(11.7,7.3,5.1); a*=.5; } return v; }
void main(){
  vec2 p=(gl_FragCoord.xy*2.-uRes)/min(uRes.x,uRes.y);
  float r=length(p);
  if(r>1.){ gl_FragColor=vec4(0.); return; }
  float z=sqrt(max(0.,1.-r*r));
  // spherical lens: the field compresses toward the rim like thick glass
  vec2 q=p*(1.15-.35*z);
  // heavier than smoke: the masses slide rather than jitter, so the fast
  // harmonics are gone and the drift runs at about half speed
  float t=uT*.15;
  // breathing: the whole liquid swells and settles on ONE rhythm. A second
  // harmonic at .68 used to ride on top, and a fast beat over a slow swell reads
  // as the liquid trembling \u2014 the drift and the advection already carry the
  // interior's life.
  float br=.5+.45*sin(uT*.26);
  q*=1.12-.18*br;
  // three masses on sum-of-sines paths \u2014 every direction, no gravity
  vec2 c1=.45*vec2(sin(t*1.6+.5)+.34*sin(t*2.5),      cos(t*1.3)+.34*sin(t*2.1+1.2));
  vec2 c2=.50*vec2(sin(t*1.0+2.8)+.34*cos(t*2.7),     sin(t*2.2+4.1)+.34*cos(t*1.7));
  vec2 c3=.40*vec2(cos(t*1.9+1.9)+.34*sin(t*1.5+3.3), sin(t*1.4+5.6)+.34*cos(t*2.3));
  float t2=uT*.13;
  // vortex flow around the drifting cores \u2014 the smoke swirls like real fluid
  vec2 v1=q-c1, v2=q-c2, v3=q-c3;
  vec2 flow= vec2(-v1.y,v1.x)/(dot(v1,v1)+.22)
           - vec2(-v2.y,v2.x)/(dot(v2,v2)+.30)
           + vec2(-v3.y,v3.x)/(dot(v3,v3)+.26);
  // flowmap advection: two phase-shifted samples crossfaded, so features drift
  // and stretch ALONG the flow. Long cycles and a weak noise-time term keep the
  // motion in the advection \u2014 that is the difference between flowing and boiling.
  float ph=fract(t2*.34), phB=fract(t2*.34+.5);
  float n1=fbm(vec3((q-flow*.40*ph )*2.2, t2*.06));
  float n2=fbm(vec3((q-flow*.40*phB)*2.2, t2*.06+11.3));
  float w=abs(ph*2.-1.);
  float n=mix(n1,n2,w);
  float d=exp(-dot(q-c1,q-c1)/.30)
        + .85*exp(-dot(q-c2,q-c2)/.36)
        + .75*exp(-dot(q-c3,q-c3)/.24);
  d*=.7+.9*n;       // smoke texture carves the drifting masses
  // Ambient haze. HALF of what it was: at .5 it filled the space between the
  // masses and the sphere read as green mist in a ball. Jade is depth first and
  // light second, and the voids have to stay dark or nothing reads as deep.
  d+=n*.26;
  d*=.75+.5*br;     // density breathes with the swell
  d*=.15+.85*smoothstep(1.,.72,r); // thins toward the rim so the shell reads
  float dd=clamp(d,0.,1.6);
  // silky ridge veins where the noise folds back on itself
  float vein=pow(1.-abs(2.*n-1.),3.);
  /*
   * The filaments \u2014 threads of light caught in the moving liquid. Three things
   * make them read as strands rather than as decoration, and each is load-bearing:
   *
   *  - **Stretched into the flow.** pow(1-|2f-1|,k) traces the field's 0.5 level
   *    set, and the level set of an isotropic field is a CLOSED CONTOUR: on its
   *    own this term draws loops, and no exponent turns a loop into a strand.
   *    Rotating the sample into the flow's frame and compressing one axis is what
   *    elongates those contours along the current.
   *  - **Advected on the same two-phase crossfade as the masses**, so they travel
   *    with the liquid instead of boiling in place.
   *  - **Gated on the flow's own speed.** Ungated they sit at one brightness
   *    across the whole sphere, which reads as cracks in the glass rather than as
   *    structure being carried. Bright in the fast water, faint in the slack.
   *
   * One noise per phase, not a whole fbm: a second octave was visibly busier
   * without being better, and it cost a third again as much.
   */
  vec2 fd=normalize(flow+vec2(1e-4,1e-4));
  mat2 fr=mat2(fd.x,fd.y,-fd.y,fd.x);
  vec2 sa=fr*(q-flow*.40*ph ); sa.x*=.30;
  vec2 sb=fr*(q-flow*.40*phB); sb.x*=.30;
  float f=mix(noise(vec3(sa*6.4, t2*.10)), noise(vec3(sb*6.4, t2*.10+4.2)), w);
  // The density gate opens EARLIER than the emission's does, and that gap is
  // deliberate: with the ambient stop dark, gating both at the same density put
  // every visible thing in one lit patch and left the rest of the sphere an empty
  // dark field. The threads reach into the shade, where they are structure without
  // being light.
  float fil=pow(1.-abs(2.*f-1.), 8.+7.*n)
          * smoothstep(.20,.88,dd)
          * clamp(length(flow)*.42, .18, 1.);
  // Subsurface: light that entered the stone, scattered, and left again. The
  // depth z was already in hand for the lens, so this costs nothing new.
  float sss=pow(z,1.7);
  float fres=pow(1.-z,3.6);   // the polished edge
  // The three constants are the FALLBACK ramp, used only when the token could
  // not be resolved (uTintMix = 0). With a tint in hand the same ramp is rebuilt
  // around it, so the shading relationships survive a hue swing to amber or red.
  // The AMBIENT stop \u2014 the liquid where nothing is happening \u2014 and it is the
  // sphere's floor, not its middle. Measured at its old value it sat at luminance
  // .455, so the darkest pixel anywhere in the Core was a mid tone and there was
  // nothing for the fire to be bright against. The dense masses are lit by the
  // emitters below; this is the dark they are lit against.
  vec3 cMid =mix(vec3(.045,.30,.20), uTint*.62,                 uTintMix);
  // The dark end, and it is DARK: the shade a light has to be seen against. At
  // its old value the deepest liquid still sat above mid grey, so the sphere had
  // a glow with nothing to glow out of. Same hue as the rest of the ramp, a third
  // of the luminance.
  vec3 cDeep=mix(vec3(.01,.16,.105), uTint*.26,                 uTintMix);
  // Its white target is a GREEN-white, not a neutral one. Pulling a green toward
  // pure white raises blue fastest \u2014 the highlight went cyan against the body and
  // put a fringe on everything it touched.
  vec3 cMint=mix(vec3(.62,.97,.72), mix(uTint,vec3(.95,1.,.90),.62), uTintMix);
  // The emission colour, and the reason it is its own stop: cMint is the mint the
  // glass REFLECTS, so it is mixed most of the way to white and desaturates as it
  // brightens. A source does the opposite \u2014 it gets more saturated the hotter it
  // is. This one keeps its chroma at full brightness, which is the difference
  // between a pale sphere and a lit one.
  // The emitter is the tint SCALED, not the tint mixed toward some brighter
  // colour, and that is the whole point: multiplying a triple by a scalar leaves
  // its channel ratios alone, so the emission is the brand's exact hue at a
  // higher luminance. Mixing toward a hand-picked bright green instead put the
  // glow at 122\xB0 against the brand's 159\xB0 \u2014 a spring green lit next to a jade
  // one, which is visible as a clash long before anyone measures it. The fallback
  // is the fallback ramp's own mid scaled the same way, so both branches agree.
  vec3 cGlow=mix(vec3(.15,1.,.68), uTint*1.9, uTintMix);
  vec3 c=mix(cMid,cDeep,smoothstep(.55,1.45,dd));
  // The broad vein system, pulled back from .55. It and the filaments are two
  // ridge systems over the same field: at full strength they overlay into a
  // scribble and neither is legible.
  c=mix(c,cMint,vein*.34*smoothstep(.15,.7,dd));
  // Pulled back from .85. cMint is near-white, so this term was lifting the whole
  // mid-range toward it \u2014 a broad wash that flattened exactly the range the depth
  // has to live in.
  c=mix(c,cMint,pow(clamp(n-.5,0.,1.),2.)*.58*smoothstep(.2,.8,dd));
  /*
   * DEPTH, applied to the base ONLY \u2014 before a single emitter runs.
   *
   * This ordering is the whole trick. Deepening at the end would drag the glow
   * down with the shade and the sphere would just get darker; deepening the base
   * first means the darks fall away and the light added afterwards stands out
   * against them. Bright parts glow because the dark parts got darker.
   *
   * Hue-preserving: a gamma on the LUMINANCE, with all three channels scaled by
   * the same factor. Gamma-ing the channels independently would pull the ratios
   * apart and slide the hue toward whichever channel is largest, which for this
   * ramp is a slide toward green.
   */
  float L=dot(c,vec3(.2126,.7152,.0722));
  c*= L>1e-4 ? pow(L,1.42)/L : 1.;
  // The strands mix toward the EMISSIVE stop, not the reflective one. cMint is
  // mixed most of the way to white and so carries blue: against the green body it
  // put a cyan fringe on every thread, which read as chromatic aberration rather
  // than as light. .46, not higher \u2014 past that the threads stop being in the
  // liquid and start being drawn on it.
  c=mix(c,cGlow,fil*.46);
  /*
   * EMISSION \u2014 the inner light, and the thing the sphere had none of. Everything
   * above only ever MIXED between ramp stops, which can lighten a colour but can
   * never make it brighter than the brightest stop: a liquid lit entirely by
   * being paler. Adding light instead of interpolating toward it is what lets the
   * dense masses read as the source.
   *
   * Three emitters, deliberately not one flat centre glow \u2014 a uniform hot middle
   * reads as a torch pointed at the glass:
   *  - the MASSES, so the light lives in the moving liquid and travels with it
   *  - the FILAMENTS, hottest of all, so the threads are light rather than paint
   *  - the DEPTH, a soft bloom through the body of the stone
   *
   * The limb multiply below then cuts it back at the edge, so emission never
   * flattens the roundness the dark limb buys.
   */
  float emit = smoothstep(.42,1.30,dd)*.26
             + fil*.44
             + sss*.12;
  // Reinhard rolloff on the emission, not a clamp. The three terms can sum past
  // 1 where a hot filament crosses a dense mass, and a hard clip there drives
  // whichever channel saturates first \u2014 green \u2014 and the hue slides off the brand
  // exactly at the brightest, most-looked-at pixels. This compresses the highs
  // instead, so the hot spots keep their chroma.
  emit = emit/(1.+emit*.75);
  c += cGlow*emit*1.7;
  // The dark limb. A cabochon of jade is DARKEST just inside its edge, because
  // that is the longest path light takes through the stone. Without it a sphere
  // reads as a flat lit disc however good its interior is \u2014 this one line does
  // more for the roundness than everything above it.
  c*=1.-.20*pow(1.-z,2.2);
  // The rim, now the ONLY thing drawing the sphere's edge: the shell's 1.5px
  // hairline is gone, because an outline is what a lit body does not have. So it
  // is stronger than it was, and it is emissive rather than a mix \u2014 an edge made
  // of light reads as a boundary without reading as a drawn line.
  c += cGlow*fres*.30;
  /*
   * HUE-PRESERVING highlight rolloff, and the reason it exists is measured: with
   * the emission added, green railed at 1.0 across about 7% of the sphere. That
   * is not merely "too bright" \u2014 once one channel clips, the hue of the pixel is
   * decided by whatever the OTHER two happened to be, and since every stop in
   * this ramp is a blue-leaning green (jade is), the hottest and most-looked-at
   * pixels drifted cyan. Balancing the emitter's own channels did not fix it,
   * because the clipping was in the sum, not in one term.
   *
   * So: find the brightest channel, soft-knee THAT, and scale all three by the
   * same factor. The ratio between them is untouched, so a hot pixel becomes a
   * more saturated green and never a different colour. Nothing can exceed 1 after
   * this, which means the driver's own clamp never gets to pick a hue for us.
   */
  float mx=max(max(c.r,c.g),c.b);
  // Knee at .95, not .72. Below the knee nothing is touched, so the only thing
  // this compresses is genuine overflow \u2014 at .72 it was flattening the whole top
  // end, which is exactly the range the glow needs, and the sphere lost its
  // brights to a safety measure meant only to stop clipping.
  float rolled=mx/(1.+max(mx-.95,0.));
  c*= mx>1e-4 ? rolled/mx : 1.;
  /*
   * The liquid is a BODY, not a veil \u2014 and this is what makes the dark parts
   * dark. Alpha used to track density alone, which meant the voids deepened for
   * contrast were also the most transparent: on a light page the surface flooded
   * straight through them and the darkest pixel in the sphere came back as
   * luminance .54, lighter than mid grey. No colour change can fix that, because
   * a dark colour at low alpha over white is not dark. So the shade gets opacity
   * to be dark IN, and density now modulates the top .26 rather than the whole
   * range. The glass reads as glass from the shell's highlights and rim, which sit
   * above this and are unaffected.
   */
  float a=.74+.26*(1.-exp(-dd*2.6));
  // The rim stays present even where the liquid is thin, so the stone has an
  // edge instead of fading out into the glass.
  a=mix(a,1.,fres*.34);
  a*=smoothstep(1.,.985,r);
  gl_FragColor=vec4(c*a,a);
}`;
  var VERTEX_SHADER = "attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}";
  var FRAME_MS = 1e3 / 24;
  var MIN_BUFFER = 96;
  var MAX_BUFFER = 160;
  function coreBufferSize(cssPx) {
    if (!Number.isFinite(cssPx) || cssPx <= 0) {
      return MAX_BUFFER;
    }
    const displayed = Math.round(cssPx);
    const floor = Math.min(MIN_BUFFER, displayed);
    return Math.min(MAX_BUFFER, Math.max(floor, Math.round(cssPx * 0.9)));
  }
  function tryCreateResizeObserver(onWidth) {
    if (typeof ResizeObserver === "undefined") {
      return null;
    }
    try {
      return new ResizeObserver((entries) => {
        const width = entries[0]?.contentRect.width;
        if (width !== void 0) {
          onWidth(width);
        }
      });
    } catch {
      return null;
    }
  }
  function tryObserveOnScreen(canvas, onChange) {
    if (typeof IntersectionObserver === "undefined") {
      return null;
    }
    try {
      const observer = new IntersectionObserver((entries) => {
        const latest = entries[entries.length - 1];
        if (latest) {
          onChange(latest.isIntersecting);
        }
      });
      observer.observe(canvas);
      return observer;
    } catch {
      return null;
    }
  }
  var SPEED = {
    idle: 1,
    listening: 1.35,
    working: 2.1,
    success: 0.8,
    attention: 1.5,
    error: 1.2,
    quiet: 0.35,
    unavailable: 0
  };
  function resolveTint(host) {
    const probe = document.createElement("span");
    probe.style.color = "var(--coreTint)";
    probe.style.position = "absolute";
    probe.style.pointerEvents = "none";
    host.appendChild(probe);
    const computed = getComputedStyle(probe).color;
    probe.remove();
    const parts = computed.match(/[\d.]+/g);
    if (!parts || parts.length < 3) {
      return null;
    }
    return [
      Number(parts[0]) / 255,
      Number(parts[1]) / 255,
      Number(parts[2]) / 255
    ];
  }
  function buildProgram(gl) {
    const compile = (type, source) => {
      const shader = gl.createShader(type);
      if (!shader) {
        return null;
      }
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
        gl.deleteShader(shader);
        return null;
      }
      return shader;
    };
    const program = gl.createProgram();
    const vs = compile(gl.VERTEX_SHADER, VERTEX_SHADER);
    const fs = compile(gl.FRAGMENT_SHADER, FRAGMENT_SHADER);
    const release = () => {
      if (vs) {
        gl.deleteShader(vs);
      }
      if (fs) {
        gl.deleteShader(fs);
      }
    };
    if (!program || !vs || !fs) {
      release();
      if (program) {
        gl.deleteProgram(program);
      }
      return null;
    }
    gl.attachShader(program, vs);
    gl.attachShader(program, fs);
    gl.linkProgram(program);
    const linked = gl.getProgramParameter(program, gl.LINK_STATUS);
    release();
    if (!linked) {
      gl.deleteProgram(program);
      return null;
    }
    return program;
  }
  function runLiquidLoop({
    gl,
    canvas,
    uRes,
    uT,
    speed,
    reduced,
    bufferSize
  }) {
    let time = 42.7;
    let last = performance.now();
    let frame = 0;
    let timer = 0;
    let drawnOnce = false;
    let onScreen = true;
    let windowFocused = isWindowFocused();
    const still = reduced || speed === 0;
    let configured = 0;
    const draw = (now) => {
      const delta = Math.min((now - last) / 1e3, 0.08);
      last = now;
      if (!reduced) {
        time += delta * speed;
      }
      const size = bufferSize();
      if (configured !== size) {
        configured = size;
        canvas.width = size;
        canvas.height = size;
        gl.viewport(0, 0, size, size);
        gl.uniform2f(uRes, size, size);
      }
      gl.uniform1f(uT, time);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
      drawnOnce = true;
    };
    const seen = () => onScreen && !document.hidden && windowFocused;
    const pump = (now) => {
      frame = 0;
      if (gl.isContextLost()) {
        return;
      }
      if (drawnOnce && !seen()) {
        return;
      }
      draw(now);
      if (still) {
        return;
      }
      timer = window.setTimeout(() => {
        timer = 0;
        frame = requestAnimationFrame(pump);
      }, FRAME_MS);
    };
    const wake = () => {
      if (frame || timer || !seen()) {
        return;
      }
      last = performance.now();
      frame = requestAnimationFrame(pump);
    };
    document.addEventListener("visibilitychange", wake);
    const releaseFocus = subscribeToWindowFocus((focused2) => {
      if (focused2 === windowFocused) {
        return;
      }
      windowFocused = focused2;
      wake();
    });
    const onScreenObserver = tryObserveOnScreen(canvas, (visible) => {
      onScreen = visible;
      wake();
    });
    frame = requestAnimationFrame(pump);
    return {
      wake,
      stop: () => {
        cancelAnimationFrame(frame);
        window.clearTimeout(timer);
        document.removeEventListener("visibilitychange", wake);
        releaseFocus();
        onScreenObserver?.disconnect();
      }
    };
  }
  function CoreLiquid({
    state = "idle",
    className = ""
  }) {
    const ref = (0, import_react16.useRef)(null);
    const reduced = usePrefersReducedMotion();
    const [contextEpoch, setContextEpoch] = (0, import_react16.useState)(0);
    (0, import_react16.useEffect)(() => {
      const canvas = ref.current;
      if (!canvas) {
        return;
      }
      const onLost = (event) => {
        event.preventDefault();
        canvas.classList.add("off");
      };
      const onRestored = () => setContextEpoch((epoch) => epoch + 1);
      canvas.addEventListener("webglcontextlost", onLost);
      canvas.addEventListener("webglcontextrestored", onRestored);
      return () => {
        canvas.removeEventListener("webglcontextlost", onLost);
        canvas.removeEventListener("webglcontextrestored", onRestored);
      };
    }, []);
    (0, import_react16.useEffect)(retainWindowFocusSignal, []);
    (0, import_react16.useEffect)(() => {
      const canvas = ref.current;
      if (!canvas) {
        return;
      }
      const fallBackToCSS = () => canvas.classList.add("off");
      const gl = canvas.getContext("webgl", {
        alpha: true,
        // A 25px sphere in the shell's rail must not be the reason a laptop switches
        // to its discrete GPU: that costs battery for the whole session, for a
        // subject whose entire frame is one triangle. The hint is advisory — a
        // machine with one GPU ignores it — which is why it is safe to state
        // unconditionally rather than per call site.
        powerPreference: "low-power",
        // Off, and not an oversight: the whole frame is ONE triangle covering the
        // clip volume, so there is no geometry edge for MSAA to smooth. It would
        // multiply the samples per pixel to antialias nothing.
        antialias: false,
        premultipliedAlpha: true
      });
      if (!gl) {
        fallBackToCSS();
        return;
      }
      const program = buildProgram(gl);
      if (!program) {
        fallBackToCSS();
        return;
      }
      gl.useProgram(program);
      canvas.classList.remove("off");
      const buffer = gl.createBuffer();
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      gl.bufferData(
        gl.ARRAY_BUFFER,
        new Float32Array([-1, -1, 3, -1, -1, 3]),
        gl.STATIC_DRAW
      );
      const attr = gl.getAttribLocation(program, "a");
      gl.enableVertexAttribArray(attr);
      gl.vertexAttribPointer(attr, 2, gl.FLOAT, false, 0, 0);
      const uRes = gl.getUniformLocation(program, "uRes");
      const uT = gl.getUniformLocation(program, "uT");
      const uTint = gl.getUniformLocation(program, "uTint");
      const uTintMix = gl.getUniformLocation(program, "uTintMix");
      const host = canvas.parentElement ?? canvas;
      const tint = resolveTint(host);
      if (tint) {
        gl.uniform3f(uTint, tint[0], tint[1], tint[2]);
        const authored = Number.parseFloat(
          getComputedStyle(host).getPropertyValue("--coreTintMix")
        );
        gl.uniform1f(uTintMix, Number.isFinite(authored) ? authored : 0.22);
      } else {
        gl.uniform1f(uTintMix, 0);
      }
      let bufferSize = coreBufferSize(canvas.clientWidth);
      const loop = runLiquidLoop({
        gl,
        canvas,
        uRes,
        uT,
        speed: SPEED[state],
        reduced,
        bufferSize: () => bufferSize
      });
      const observer = tryCreateResizeObserver((width) => {
        bufferSize = coreBufferSize(width);
        loop.wake();
      });
      observer?.observe(canvas);
      return () => {
        loop.stop();
        observer?.disconnect();
        gl.deleteProgram(program);
        gl.deleteBuffer(buffer);
      };
    }, [reduced, state, contextEpoch]);
    return /* @__PURE__ */ React.createElement("canvas", { ref, className: `core-fluid ${className}`.trim() });
  }

  // frontend/src/design-system/margince-core.tsx
  function MarginceCoreScene({
    state = "idle",
    progress,
    size = "hero",
    feed = true,
    className = ""
  }) {
    const classes = ["core", size === "md" ? "core-md" : "", className].filter(Boolean).join(" ");
    return /* @__PURE__ */ React.createElement("div", { className: classes, "data-core-state": state, "aria-hidden": "true" }, /* @__PURE__ */ React.createElement("span", { className: "core-glow" }), /* @__PURE__ */ React.createElement("span", { className: "core-caustic" }), /* @__PURE__ */ React.createElement("div", { className: "core-tilt" }, /* @__PURE__ */ React.createElement("div", { className: "core-glass" }, /* @__PURE__ */ React.createElement("span", { className: "core-liquid" }, /* @__PURE__ */ React.createElement(CoreLiquid, { state })))), progress === void 0 ? null : /* @__PURE__ */ React.createElement("svg", { className: "core-progress", viewBox: "0 0 100 100", "aria-hidden": "true" }, /* @__PURE__ */ React.createElement("circle", { cx: "50", cy: "50", r: "48.5", pathLength: "100" }), /* @__PURE__ */ React.createElement(
      "circle",
      {
        className: "core-progress-value",
        cx: "50",
        cy: "50",
        r: "48.5",
        pathLength: "100",
        strokeDasharray: `${Math.max(0, Math.min(1, progress)) * 100} 100`
      }
    )), feed ? /* @__PURE__ */ React.createElement(CoreFeed, null) : null);
  }

  // frontend/src/design-system/margince-workbench.tsx
  init_define_import_meta_env();
  var import_react17 = __toESM(require_react_shim(), 1);
  function MarginceWorkbench({
    state,
    progress,
    eyebrow,
    title,
    status,
    configured,
    configuredSummary,
    locale,
    runtime,
    runtimeLabels,
    steps,
    children,
    artifact,
    variant = "split",
    footerLabel,
    stepLabel,
    person,
    personAction
  }) {
    const rail = variant === "rail";
    const brand = /* @__PURE__ */ React.createElement("header", { className: "mw-brand" }, /* @__PURE__ */ React.createElement(
      MarginceCoreScene,
      {
        state,
        progress,
        feed: false,
        className: "mw-core"
      }
    ), /* @__PURE__ */ React.createElement("div", { className: "mw-identity" }, /* @__PURE__ */ React.createElement("span", null, eyebrow), /* @__PURE__ */ React.createElement("h1", null, title), /* @__PURE__ */ React.createElement("p", null, /* @__PURE__ */ React.createElement("i", { "data-state": state, "aria-hidden": true }), " ", status)), !rail && /* @__PURE__ */ React.createElement(
      AiRuntimeChip,
      {
        runtime,
        configured,
        labels: runtimeLabels,
        locale
      }
    ));
    const stepRail = steps && steps.length > 0 ? rail ? /* @__PURE__ */ React.createElement(StepProgress, { steps, label: stepLabel }) : /* @__PURE__ */ React.createElement(StepRail, { steps }) : null;
    return /* @__PURE__ */ React.createElement("div", { className: `mw-shell${rail ? " is-rail" : ""}` }, /* @__PURE__ */ React.createElement("div", { className: `mw-body ${artifact ? "has-artifact" : ""}` }, /* @__PURE__ */ React.createElement("section", { className: "mw-conversation" }, rail ? /* @__PURE__ */ React.createElement(React.Fragment, null, brand, /* @__PURE__ */ React.createElement("div", { className: "mw-aifooter" }, footerLabel !== void 0 && /* @__PURE__ */ React.createElement("span", { className: "mw-aifooter-label" }, footerLabel), /* @__PURE__ */ React.createElement(
      AiRuntimeChip,
      {
        runtime,
        configured,
        labels: runtimeLabels,
        locale,
        showTokens: true
      }
    ), /* @__PURE__ */ React.createElement("small", { className: "mw-aifooter-model", title: configured }, configuredSummary ?? configured)), stepRail) : /* @__PURE__ */ React.createElement(React.Fragment, null, stepRail, brand), children, rail && (person || personAction) && /* @__PURE__ */ React.createElement("div", { className: "mw-person" }, person && /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement("span", { className: "mw-person-avatar", "aria-hidden": true }, person.name.slice(0, 1).toUpperCase()), /* @__PURE__ */ React.createElement("span", { className: "mw-person-id" }, /* @__PURE__ */ React.createElement("b", null, person.name), /* @__PURE__ */ React.createElement("small", null, person.detail))), personAction && /* @__PURE__ */ React.createElement("span", { className: "mw-person-action" }, personAction))), artifact && /* @__PURE__ */ React.createElement("aside", { className: "mw-artifact" }, artifact)));
  }
  var STEP_STATE_WORD = {
    done: "ob.live.stateDone",
    now: "ob.live.stateNow",
    todo: "ob.live.stateWaiting"
  };
  function StepRail({ steps }) {
    const t = useT();
    return (
      // The explicit role survives `list-style: none`, which Safari otherwise
      // treats as a licence to drop list semantics — and position in the list is
      // the only thing telling a screen reader this is stop two of five.
      // biome-ignore lint/a11y/noRedundantRoles: the role is what keeps the list a list in Safari/VoiceOver once the bullets are styled off.
      /* @__PURE__ */ React.createElement("ol", { className: "mw-steps", role: "list" }, steps.map((step, index) => /* @__PURE__ */ React.createElement(
        "li",
        {
          key: step.label,
          className: `mw-step is-${step.state}`,
          "aria-current": step.state === "now" ? "step" : void 0
        },
        /* @__PURE__ */ React.createElement("b", { "aria-hidden": true }, index + 1),
        step.label,
        /* @__PURE__ */ React.createElement("span", { className: "sr-only" }, t(STEP_STATE_WORD[step.state]))
      )))
    );
  }
  function StepProgress({
    steps,
    label
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: "mw-progress" }, label !== void 0 && /* @__PURE__ */ React.createElement("span", { className: "mw-progress-label" }, label), /* @__PURE__ */ React.createElement("span", { className: "mw-progress-track", "aria-hidden": true }, steps.map((step) => /* @__PURE__ */ React.createElement("i", { key: step.label, className: `is-${step.state}` }))));
  }
  function AiRuntimeChip({
    runtime,
    configured,
    labels,
    locale,
    showTokens = false
  }) {
    const [pinned, setPinned] = (0, import_react17.useState)(false);
    const [hovered, setHovered] = (0, import_react17.useState)(false);
    const [focused2, setFocused] = (0, import_react17.useState)(false);
    const [dismissed, setDismissed] = (0, import_react17.useState)(false);
    const popoverId = (0, import_react17.useId)();
    const wrapper = (0, import_react17.useRef)(null);
    const open = !dismissed && (pinned || hovered || focused2);
    (0, import_react17.useEffect)(() => {
      const root = wrapper.current;
      if (!root) {
        return;
      }
      const enter = () => {
        setHovered(true);
        setDismissed(false);
      };
      const leave = () => {
        setHovered(false);
        setDismissed(false);
      };
      root.addEventListener("mouseenter", enter);
      root.addEventListener("mouseleave", leave);
      return () => {
        root.removeEventListener("mouseenter", enter);
        root.removeEventListener("mouseleave", leave);
      };
    }, []);
    (0, import_react17.useEffect)(() => {
      if (!open) {
        return;
      }
      const close = () => {
        setPinned(false);
        setDismissed(true);
      };
      function onKeyDown(event) {
        if (event.key === "Escape") {
          close();
        }
      }
      function onPointerDown(event) {
        const target = event.target;
        if (target instanceof Node && !wrapper.current?.contains(target)) {
          close();
        }
      }
      document.addEventListener("keydown", onKeyDown);
      document.addEventListener("pointerdown", onPointerDown);
      return () => {
        document.removeEventListener("keydown", onKeyDown);
        document.removeEventListener("pointerdown", onPointerDown);
      };
    }, [open]);
    const spend = runtime ? formatMicroUSD(runtime.estimated_cost_microusd, locale) : labels.awaiting;
    return /* @__PURE__ */ React.createElement("div", { className: "mw-aistat", ref: wrapper }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "mw-aistat-btn",
        "aria-expanded": open,
        "aria-controls": popoverId,
        "aria-label": `${labels.chip}: ${spend}`,
        onClick: () => {
          setPinned(!pinned);
          setDismissed(pinned);
        },
        onFocus: () => setFocused(true),
        onBlur: () => {
          setFocused(false);
          setDismissed(false);
        }
      },
      /* @__PURE__ */ React.createElement("i", { "aria-hidden": true }),
      /* @__PURE__ */ React.createElement("strong", null, spend),
      showTokens && runtime && /* @__PURE__ */ React.createElement("small", { className: "mw-aistat-tok" }, new Intl.NumberFormat(locale, {
        notation: "compact",
        maximumFractionDigits: 1
      }).format(runtime.tokens_in + runtime.tokens_out), labels.tokensShort !== void 0 && ` ${labels.tokensShort}`),
      /* @__PURE__ */ React.createElement(ChevronDown, { className: "mw-aistat-caret", "aria-hidden": true, size: 12 })
    ), /* @__PURE__ */ React.createElement("div", { className: "mw-aistat-pop", id: popoverId, hidden: !open }, /* @__PURE__ */ React.createElement("p", { className: "mw-aistat-h" }, labels.answering), /* @__PURE__ */ React.createElement("dl", { className: "mw-aistat-rows" }, /* @__PURE__ */ React.createElement(RuntimeRow, { label: labels.configured, value: configured }), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.used,
        value: servedModels(runtime) || labels.awaiting
      }
    ), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.route,
        value: routes(runtime) || labels.unavailable
      }
    ), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.calls,
        value: runtime ? String(runtime.call_attempts) : labels.unavailable
      }
    ), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.tokens,
        value: runtime ? new Intl.NumberFormat(locale).format(
          runtime.tokens_in + runtime.tokens_out
        ) : labels.unavailable
      }
    ), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.latency,
        value: runtime ? `${new Intl.NumberFormat(locale).format(runtime.latency_ms)} ms` : labels.unavailable
      }
    ), /* @__PURE__ */ React.createElement(
      RuntimeRow,
      {
        label: labels.estimatedCost,
        value: runtime ? spend : labels.unavailable,
        note: runtime?.unpriced_calls ? labels.partial : void 0
      }
    )), /* @__PURE__ */ React.createElement("p", { className: "mw-aistat-f" }, labels.scope)));
  }
  function RuntimeRow({
    label,
    value,
    note
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: "mw-aistat-r" }, /* @__PURE__ */ React.createElement("dt", null, label), /* @__PURE__ */ React.createElement("dd", null, value, note && /* @__PURE__ */ React.createElement("small", null, note)));
  }
  function servedModels(runtime) {
    return unique(
      (runtime?.models ?? []).map((entry) => entry.served_model).filter(Boolean)
    ).join(" + ");
  }
  function routes(runtime) {
    return unique(
      (runtime?.models ?? []).map(
        (entry) => `${entry.task} \xB7 ${entry.tier} \xB7 ${entry.provider}`
      )
    ).join(" + ");
  }
  function unique(values) {
    return values.filter((value, index) => values.indexOf(value) === index);
  }
  function formatMicroUSD(value, locale) {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency: "USD",
      minimumFractionDigits: value > 0 && value < 1e4 ? 4 : 2,
      maximumFractionDigits: 6
    }).format(value / 1e6);
  }

  // frontend/src/design-system/moneyinput.tsx
  init_define_import_meta_env();
  var import_react18 = __toESM(require_react_shim(), 1);
  function MoneyInput({
    valueMinor,
    onChangeMinor,
    onBlur,
    ...rest
  }) {
    const [text, setText] = (0, import_react18.useState)((valueMinor / 100).toFixed(2));
    const lastCommittedMinor = (0, import_react18.useRef)(valueMinor);
    (0, import_react18.useEffect)(() => {
      if (valueMinor !== lastCommittedMinor.current) {
        setText((valueMinor / 100).toFixed(2));
        lastCommittedMinor.current = valueMinor;
      }
    }, [valueMinor]);
    return /* @__PURE__ */ React.createElement(
      TextInput,
      {
        type: "number",
        value: text,
        onChange: (event) => {
          setText(event.target.value);
          if (event.target.value.trim() === "") {
            return;
          }
          const parsed = Number(event.target.value);
          if (!Number.isNaN(parsed)) {
            const minor = Math.round(parsed * 100);
            lastCommittedMinor.current = minor;
            onChangeMinor(minor);
          }
        },
        onBlur: (event) => {
          setText((lastCommittedMinor.current / 100).toFixed(2));
          onBlur?.(event);
        },
        step: "0.01",
        ...rest
      }
    );
  }

  // frontend/src/design-system/panel.tsx
  init_define_import_meta_env();
  function Panel({
    title,
    titleAction,
    footer,
    children,
    className
  }) {
    return /* @__PURE__ */ React.createElement("section", { className: ["panel", className ?? ""].filter(Boolean).join(" ") }, title && /* @__PURE__ */ React.createElement("header", { className: "panel-head" }, /* @__PURE__ */ React.createElement("h2", null, title), titleAction), children, footer && /* @__PURE__ */ React.createElement("footer", { className: "panel-foot" }, footer));
  }
  function PanelBody({
    children,
    className
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: ["panel-body", className ?? ""].filter(Boolean).join(" ") }, children);
  }
  function PanelRow({
    children,
    className
  }) {
    return /* @__PURE__ */ React.createElement("div", { className: ["panel-row", className ?? ""].filter(Boolean).join(" ") }, children);
  }

  // frontend/src/design-system/passportselect.tsx
  init_define_import_meta_env();
  function ScopeChips({ scopes }) {
    return /* @__PURE__ */ React.createElement(React.Fragment, null, scopes.map((scope) => /* @__PURE__ */ React.createElement("span", { key: scope, className: "badge" }, scope)));
  }
  function PassportSelect({
    options,
    value,
    onChange,
    allowEmpty,
    emptyLabel,
    ariaLabel
  }) {
    const t = useT();
    const empty = allowEmpty ? [{ value: "", label: emptyLabel ?? t("passport.noneOption") }] : [];
    return /* @__PURE__ */ React.createElement(
      Select,
      {
        "aria-label": ariaLabel ?? t("passport.select"),
        options: [
          ...empty,
          ...options.map((option) => ({
            value: option.id,
            label: option.label
          }))
        ],
        value,
        onChange
      }
    );
  }

  // frontend/src/design-system/provider-mark.tsx
  init_define_import_meta_env();
  function providerBrandName(providerKey) {
    if (providerKey === "google") {
      return "Google";
    }
    if (providerKey === "microsoft") {
      return "Microsoft";
    }
    return null;
  }
  function ProviderMark({
    providerKey
  }) {
    if (providerKey === "google") {
      return /* @__PURE__ */ React.createElement(
        "svg",
        {
          className: "provider-mark",
          viewBox: "0 0 24 24",
          "aria-hidden": "true",
          focusable: "false"
        },
        /* @__PURE__ */ React.createElement(
          "path",
          {
            fill: "#4285F4",
            d: "M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.76h3.56c2.08-1.92 3.28-4.74 3.28-8.09Z"
          }
        ),
        /* @__PURE__ */ React.createElement(
          "path",
          {
            fill: "#34A853",
            d: "M12 23c2.97 0 5.46-.98 7.28-2.66l-3.56-2.76c-.98.66-2.24 1.06-3.72 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23Z"
          }
        ),
        /* @__PURE__ */ React.createElement(
          "path",
          {
            fill: "#FBBC05",
            d: "M5.84 14.11a6.6 6.6 0 0 1 0-4.22V7.05H2.18a11 11 0 0 0 0 9.9l3.66-2.84Z"
          }
        ),
        /* @__PURE__ */ React.createElement(
          "path",
          {
            fill: "#EA4335",
            d: "M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1A11 11 0 0 0 2.18 7.05l3.66 2.84C6.71 7.31 9.14 5.38 12 5.38Z"
          }
        )
      );
    }
    if (providerKey === "microsoft") {
      return /* @__PURE__ */ React.createElement(
        "svg",
        {
          className: "provider-mark",
          viewBox: "0 0 24 24",
          "aria-hidden": "true",
          focusable: "false"
        },
        /* @__PURE__ */ React.createElement("path", { fill: "#F25022", d: "M2 2h9.5v9.5H2z" }),
        /* @__PURE__ */ React.createElement("path", { fill: "#7FBA00", d: "M12.5 2H22v9.5h-9.5z" }),
        /* @__PURE__ */ React.createElement("path", { fill: "#00A4EF", d: "M2 12.5h9.5V22H2z" }),
        /* @__PURE__ */ React.createElement("path", { fill: "#FFB900", d: "M12.5 12.5H22V22h-9.5z" })
      );
    }
    if (providerKey === "linkedin") {
      return /* @__PURE__ */ React.createElement(
        "svg",
        {
          className: "provider-mark",
          viewBox: "0 0 24 24",
          "aria-hidden": "true",
          focusable: "false"
        },
        /* @__PURE__ */ React.createElement("rect", { width: "24", height: "24", rx: "4", fill: "#0A66C2" }),
        /* @__PURE__ */ React.createElement(
          "path",
          {
            fill: "#fff",
            d: "M7.12 9.4H4.4V19.4h2.72zm-1.36-4.36a1.58 1.58 0 1 0 0 3.16 1.58 1.58 0 0 0 0-3.16M19.6 19.4v-5.5c0-2.95-1.57-4.32-3.67-4.32a3.17 3.17 0 0 0-2.87 1.58V9.4H10.35c.03.72 0 10 0 10h2.71v-5.58c0-.3.02-.6.11-.81a1.79 1.79 0 0 1 1.63-1.2c1.15 0 1.6.87 1.6 2.16v5.43z"
          }
        )
      );
    }
    return /* @__PURE__ */ React.createElement(KeyRound, { className: "provider-mark", "aria-hidden": "true" });
  }

  // frontend/src/design-system/rbac.tsx
  init_define_import_meta_env();
  var ROLE_LABEL_KEYS = {
    admin: "role.admin",
    manager: "role.manager",
    rep: "role.rep",
    read_only: "role.readOnly",
    ops: "role.ops"
  };
  function RoleBadge({ roleKey }) {
    const t = useT();
    const labelKey = ROLE_LABEL_KEYS[roleKey];
    return /* @__PURE__ */ React.createElement(Badge, { tone: "accent" }, labelKey ? t(labelKey) : roleKey);
  }
  function FieldGuard({
    mode,
    children
  }) {
    const t = useT();
    if (mode === "masked") {
      return (
        // NOSONAR: CSS-only mask glyph, same pattern as AutonomyDot — role=img
        // gives assistive tech the "withheld value" semantics.
        /* @__PURE__ */ React.createElement(
          "span",
          {
            role: "img",
            "aria-label": t("rbac.masked"),
            className: "t-mono",
            style: { userSelect: "none", letterSpacing: "0.2em" }
          },
          "\u2022\u2022\u2022\u2022"
        )
      );
    }
    return /* @__PURE__ */ React.createElement(React.Fragment, null, children);
  }

  // frontend/src/design-system/readings.tsx
  init_define_import_meta_env();
  function Meter({
    value,
    max,
    label,
    tone,
    flat
  }) {
    const filled = max > 0 ? Math.min(100, Math.max(0, value / max * 100)) : 0;
    return (
      // biome-ignore lint/a11y/useSemanticElements: <meter> discards the token-drawn fill and draws its own untokenised bar
      /* @__PURE__ */ React.createElement(
        "div",
        {
          className: tone ? `meterbar meterbar-${tone}` : flat ? "meterbar meterbar-flat" : "meterbar",
          role: "meter",
          "aria-label": label,
          "aria-valuenow": value,
          "aria-valuemin": 0,
          "aria-valuemax": max
        },
        /* @__PURE__ */ React.createElement("span", { style: { width: `${filled}%` } })
      )
    );
  }
  function Sparkline({
    points,
    label
  }) {
    if (points.length < 2) {
      return null;
    }
    const low = Math.min(...points);
    const high = Math.max(...points);
    const span = high - low || 1;
    const step = SPARK_WIDTH / (points.length - 1);
    const path = points.map((point, index) => {
      const x = (index * step).toFixed(1);
      const y = (SPARK_HEIGHT - (point - low) / span * (SPARK_HEIGHT - SPARK_INSET * 2) - SPARK_INSET).toFixed(1);
      return `${x},${y}`;
    }).join(" ");
    return /* @__PURE__ */ React.createElement(
      "svg",
      {
        className: "sparkline",
        viewBox: `0 0 ${SPARK_WIDTH} ${SPARK_HEIGHT}`,
        preserveAspectRatio: "none",
        role: "img",
        "aria-label": label
      },
      /* @__PURE__ */ React.createElement("polyline", { points: path })
    );
  }
  var SPARK_WIDTH = 120;
  var SPARK_HEIGHT = 32;
  var SPARK_INSET = 3;
  function Chip({
    icon: Icon2,
    children,
    href
  }) {
    const body = /* @__PURE__ */ React.createElement(React.Fragment, null, /* @__PURE__ */ React.createElement(Icon2, { size: 14, "aria-hidden": "true" }), /* @__PURE__ */ React.createElement("span", null, children));
    const destination = href && isWebUrl(href) ? href : void 0;
    if (destination) {
      return /* @__PURE__ */ React.createElement(
        "a",
        {
          className: "chip chip-link",
          href: destination,
          target: "_blank",
          rel: "noreferrer"
        },
        body
      );
    }
    return /* @__PURE__ */ React.createElement("span", { className: "chip" }, body);
  }
  function isWebUrl(href) {
    try {
      const scheme = new URL(href).protocol;
      return scheme === "https:" || scheme === "http:";
    } catch {
      return false;
    }
  }

  // frontend/src/design-system/recordpicker.tsx
  init_define_import_meta_env();
  var import_react19 = __toESM(require_react_shim(), 1);
  var SEARCH_DEBOUNCE_MS = 250;
  function RecordPicker({
    label,
    searchTargets,
    onPick,
    selected,
    disabled = false
  }) {
    const [term, setTerm] = (0, import_react19.useState)("");
    const [candidates, setCandidates] = (0, import_react19.useState)([]);
    const [searchError, setSearchError] = (0, import_react19.useState)(null);
    (0, import_react19.useEffect)(() => {
      const query = term.trim();
      if (!query) {
        setCandidates([]);
        setSearchError(null);
        return;
      }
      let cancelled = false;
      const timer = setTimeout(async () => {
        try {
          const results = await searchTargets(query);
          if (!cancelled) {
            setCandidates(results);
            setSearchError(null);
          }
        } catch (error) {
          if (!cancelled) {
            setCandidates([]);
            setSearchError(
              error instanceof Error ? error.message : "request failed"
            );
          }
        }
      }, SEARCH_DEBOUNCE_MS);
      return () => {
        cancelled = true;
        clearTimeout(timer);
      };
    }, [term, searchTargets]);
    return /* @__PURE__ */ React.createElement("div", null, /* @__PURE__ */ React.createElement(
      SearchField,
      {
        placeholder: label,
        "aria-label": label,
        value: term,
        disabled,
        onChange: (event) => setTerm(event.target.value)
      }
    ), searchError && /* @__PURE__ */ React.createElement("p", { className: "t-caption", style: { color: "var(--danger)" } }, searchError), selected && /* @__PURE__ */ React.createElement("p", { className: "recordpicker-selected", "aria-live": "polite" }, /* @__PURE__ */ React.createElement(Check, { className: "recordpicker-selected-check", "aria-hidden": true }), selected.name), candidates.length > 0 && /* @__PURE__ */ React.createElement("ul", { className: "recordpicker-options" }, candidates.map((candidate) => /* @__PURE__ */ React.createElement("li", { key: candidate.id }, /* @__PURE__ */ React.createElement(
      "button",
      {
        type: "button",
        className: "btn btn-ghost recordpicker-option",
        "aria-pressed": selected?.id === candidate.id,
        disabled,
        onClick: () => {
          onPick(candidate);
          setTerm("");
        }
      },
      candidate.name
    )))));
  }
  return __toCommonJS(design_sync_entry_exports);
})();
/*! Bundled license information:

lucide-react/dist/esm/shared/src/utils/mergeClasses.mjs:
lucide-react/dist/esm/shared/src/utils/toKebabCase.mjs:
lucide-react/dist/esm/shared/src/utils/toCamelCase.mjs:
lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs:
lucide-react/dist/esm/defaultAttributes.mjs:
lucide-react/dist/esm/shared/src/utils/hasA11yProp.mjs:
lucide-react/dist/esm/context.mjs:
lucide-react/dist/esm/Icon.mjs:
lucide-react/dist/esm/createLucideIcon.mjs:
lucide-react/dist/esm/icons/arrow-right.mjs:
lucide-react/dist/esm/icons/calendar-clock.mjs:
lucide-react/dist/esm/icons/check.mjs:
lucide-react/dist/esm/icons/chevron-down.mjs:
lucide-react/dist/esm/icons/chevron-right.mjs:
lucide-react/dist/esm/icons/columns-3.mjs:
lucide-react/dist/esm/icons/ellipsis-vertical.mjs:
lucide-react/dist/esm/icons/ellipsis.mjs:
lucide-react/dist/esm/icons/funnel.mjs:
lucide-react/dist/esm/icons/info.mjs:
lucide-react/dist/esm/icons/key-round.mjs:
lucide-react/dist/esm/icons/mail.mjs:
lucide-react/dist/esm/icons/message-circle.mjs:
lucide-react/dist/esm/icons/pencil-line.mjs:
lucide-react/dist/esm/icons/phone.mjs:
lucide-react/dist/esm/icons/plus.mjs:
lucide-react/dist/esm/icons/rows-3.mjs:
lucide-react/dist/esm/icons/search.mjs:
lucide-react/dist/esm/icons/send.mjs:
lucide-react/dist/esm/icons/square-check-big.mjs:
lucide-react/dist/esm/icons/sticky-note.mjs:
lucide-react/dist/esm/lucide-react.mjs:
  (**
   * @license lucide-react v1.28.0 - ISC
   *
   * This source code is licensed under the ISC license.
   * See the LICENSE file in the root directory of this source tree.
   *)
*/
window.MarginceDS=MarginceDS.__dsMainNs?Object.assign({},MarginceDS,MarginceDS.__dsMainNs,{__dsMainNs:undefined}):MarginceDS;

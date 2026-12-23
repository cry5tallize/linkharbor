import { Window, Events, Browser, type CancellablePromise } from '@wailsio/runtime';
import * as AppService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/appservice';
import * as SettingsService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/settingsservice';
import * as FileService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/fileservice';
import * as AccountService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/accountservice';
import * as NoteService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/noteservice';
import * as DownloadService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/downloadservice';
import * as ParsingService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/parsingservice';
import * as SearchService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/searchservice';
import * as UserService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/userservice';
import * as CacheService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/cacheservice';
import * as MonitoringService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/monitoringservice';
import type { MonitoringQuery } from '../contracts';
import * as WorkspaceService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/workspaceservice';
import * as LibraryService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/libraryservice';
import * as NoteManagementService from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/notemanagementservice';
import type { ConfiguredEntry } from '../contracts';
import { reparseFeedback } from '../reparse-feedback-store';
import { authorProfileURL, detectPlatform } from '../lib/platform';
import type { WorkspaceInput, DownloadCommand } from '../contracts';
import type { UserInput, UserProfileInput } from '../contracts';
import type { SearchInput, SearchPageInput, SearchSelection } from '../contracts';
import type { StartCollection, CollectionItemQuery } from '../contracts';
import type { LibraryInput, LibraryAuthorInput } from '../contracts';
import type {
  DownloadConfig,
  CreateDownloadTask,
  DownloadListInput,
  DownloadEventBatch,
  DownloadChangesInput,
  CreateDownloadBatch,
  SaveDownloadPreset,
} from '../contracts';
import type { StartParse, NoteListInput } from '../contracts';
import type { UpdateGeneral, CreateAccount, UpdateAccount, ReplaceCookie } from '../contracts';
import type { VideoThumbnailDiagnostics } from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/models';

async function withSignal<T>(call: CancellablePromise<T>, signal?: AbortSignal): Promise<T> {
  const cancel = () => call.cancel();
  if (signal?.aborted) cancel();
  else signal?.addEventListener('abort', cancel, { once: true });
  try {
    return await call;
  } finally {
    signal?.removeEventListener('abort', cancel);
  }
}

export const getBootstrap = (signal?: AbortSignal) => withSignal(AppService.GetBootstrap(), signal);
export const updateGeneral = (input: UpdateGeneral) =>
  withSignal(SettingsService.UpdateGeneral(input));
export const getThumbnailDiagnostics = (signal?: AbortSignal): Promise<VideoThumbnailDiagnostics> =>
  withSignal(SettingsService.GetThumbnailDiagnostics(), signal);
export const setWindowAppearance = (dark: boolean) =>
  withSignal(AppService.SetWindowAppearance(dark));
export const chooseOutputDirectory = () => withSignal(FileService.ChooseOutputDirectory());
export const minimizeWindow = () => Window.Minimise();
export const maximizeWindow = () => Window.ToggleMaximise();
export const isWindowMaximised = () => Window.IsMaximised();
export const subscribeWindowState = (listener: () => void) => {
  const off = [
    Events.Types.Common.WindowMaximise,
    Events.Types.Common.WindowUnMaximise,
    Events.Types.Common.WindowRestore,
  ].map((event) => Events.On(event, listener));
  return () => off.forEach((unsubscribe) => unsubscribe());
};
export const openAuthorProfile = (id: string, platform = detectPlatform(id)) => {
  const url = authorProfileURL(platform, id);
  if (!url) return Promise.reject(new Error('作者主页 ID 无效'));
  return Browser.OpenURL(url);
};
export const closeWindow = () => Window.Close();
export const listAccounts = (signal?: AbortSignal) => withSignal(AccountService.List(), signal);
export const createAccount = (input: CreateAccount) => withSignal(AccountService.Create(input));
export const updateAccount = (input: UpdateAccount) => withSignal(AccountService.Update(input));
export const replaceAccountCookie = (input: ReplaceCookie) =>
  withSignal(AccountService.ReplaceCookie(input));
export const setDefaultAccount = (id: string) => withSignal(AccountService.SetDefault(id));
export const validateAccount = (id: string) => withSignal(AccountService.Validate(id));
export const deleteAccount = (id: string) => withSignal(AccountService.Delete(id));
export const startParse = (input: StartParse) => withSignal(NoteService.StartParse(input));
export const listParseJobs = (signal?: AbortSignal) =>
  withSignal(NoteService.ListParseJobs(), signal);
export const getParseJob = (id: string, signal?: AbortSignal) =>
  withSignal(NoteService.GetParseJob(id), signal);
export const cancelParse = (id: string) => withSignal(NoteService.CancelParse(id));
export const listNotes = (input: NoteListInput, signal?: AbortSignal) =>
  withSignal(NoteService.ListNotes(input), signal);
export const resolveNoteSummaries = (note_ids: string[], signal?: AbortSignal) =>
  withSignal(NoteService.ResolveSummaries({ note_ids }), signal);
export const getWorkspaceSnapshot = (input: WorkspaceInput, signal?: AbortSignal) =>
  withSignal(WorkspaceService.Snapshot(input), signal);
export const listLibraryWorks = (input: LibraryInput, signal?: AbortSignal) =>
  withSignal(LibraryService.Works(input), signal);
export const listLibraryAuthors = (input: LibraryAuthorInput, signal?: AbortSignal) =>
  withSignal(LibraryService.Authors(input), signal);
export const getLibraryAuthor = (id: string, signal?: AbortSignal) =>
  withSignal(LibraryService.Author(id), signal);
export const applyDownloadCommand = (input: DownloadCommand) =>
  withSignal(DownloadService.ApplyBatch(input));
export const getNote = (id: string, signal?: AbortSignal) =>
  withSignal(NoteService.GetNote(id), signal);
export const getSnapshot = (id: string, signal?: AbortSignal) =>
  withSignal(NoteService.GetSnapshot(id), signal);
export const listSnapshots = (id: string, signal?: AbortSignal) =>
  withSignal(NoteService.ListSnapshots(id), signal);
export const getRawSnapshot = (id: string, signal?: AbortSignal) =>
  withSignal(NoteService.GetRawSnapshot(id), signal);
export const getDownloadDefaults = (signal?: AbortSignal) =>
  withSignal(DownloadService.GetDefaultConfig(), signal);
export const buildDownloadPlan = (snapshot_id: string, config: DownloadConfig) =>
  withSignal(DownloadService.BuildPlan({ snapshot_id, config }));
export const buildDownloadPlans = (snapshot_ids: string[], config: DownloadConfig) =>
  withSignal(DownloadService.BuildPlans({ snapshot_ids, config }));
export const previewDownloadPlans = (
  snapshot_ids: string[],
  config: DownloadConfig,
  signal?: AbortSignal,
) => withSignal(DownloadService.PreviewPlans({ snapshot_ids, config }), signal);
export const getMediaCandidates = (id: string, signal?: AbortSignal) =>
  withSignal(DownloadService.GetCandidateOptions(id), signal);
export const createDownloadBatch = (input: CreateDownloadBatch) =>
  withSignal(DownloadService.CreateTasks(input));
export const listDownloadPresets = (signal?: AbortSignal) =>
  withSignal(DownloadService.ListPresets(), signal);
export const saveDownloadPreset = (input: SaveDownloadPreset) =>
  withSignal(DownloadService.SavePreset(input));
export const deleteDownloadPreset = (id: string) => withSignal(DownloadService.DeletePreset(id));
export const createDownloadTask = (input: CreateDownloadTask) =>
  withSignal(DownloadService.CreateTask(input));
export const downloadActionTargets = (
  input: DownloadListInput,
  action: DownloadCommand['action'],
  signal?: AbortSignal,
) => withSignal(DownloadService.ActionTargets(input, action), signal);
export const listDownloadSummaries = (input: DownloadListInput, signal?: AbortSignal) =>
  withSignal(DownloadService.ListSummaries(input), signal);
export const listDownloadTasks = (input: DownloadListInput, signal?: AbortSignal) =>
  withSignal(DownloadService.ListTasks(input), signal);
export const queryDownloadHistory = (input: DownloadListInput, signal?: AbortSignal) =>
  withSignal(DownloadService.QueryHistory(input), signal);
export const getDownloadTask = (id: string, signal?: AbortSignal) =>
  withSignal(DownloadService.GetTask(id), signal);
export const getDownloadPreview = (id: string, signal?: AbortSignal) =>
  withSignal(DownloadService.GetPreview(id), signal);
export const openDownloadFile = (taskID: string, itemID: string) =>
  withSignal(DownloadService.OpenFile(taskID, itemID));
export const downloadMediaURL = (taskID: string, itemID: string, thumbnail = false) =>
  `/download-media/${encodeURIComponent(taskID)}/${encodeURIComponent(itemID)}${thumbnail ? '?thumb=1' : ''}`;
export const listDownloadItems = (id: string, signal?: AbortSignal) =>
  withSignal(DownloadService.ListItemSummaries(id), signal);
export const pauseDownload = (id: string) => withSignal(DownloadService.Control(id, 'pause'));
export const resumeDownload = (id: string) => withSignal(DownloadService.Control(id, 'resume'));
export const cancelDownload = (id: string) => withSignal(DownloadService.Control(id, 'cancel'));
export const retryDownload = (id: string) => withSignal(DownloadService.Control(id, 'retry'));
export const openDownloadDirectory = (id: string) => withSignal(DownloadService.OpenDirectory(id));
export const countActiveDownloads = (signal?: AbortSignal) =>
  withSignal(DownloadService.ActiveCount(), signal);
export const getDownloadActive = (signal?: AbortSignal) =>
  withSignal(DownloadService.TransferSnapshot(), signal);
export const getDownloadChanges = (input: DownloadChangesInput, signal?: AbortSignal) =>
  withSignal(DownloadService.GetChangesSince(input), signal);
export const subscribeDownloads = (listener: (batch: DownloadEventBatch) => void) =>
  Events.On('downloads:changed', (event) => listener(event.data));
export const getCollectionDefaults = (signal?: AbortSignal) =>
  withSignal(ParsingService.GetDefaultConfig(), signal);
export const startSearch = (input: SearchInput, signal?: AbortSignal) =>
  withSignal(SearchService.Start(input), signal);
export const nextSearchPage = (input: SearchPageInput, signal?: AbortSignal) =>
  withSignal(SearchService.Next(input), signal);
export const prepareSearchNotes = (input: SearchSelection) =>
  withSignal(SearchService.Prepare(input));
export const getSearchCacheStats = (signal?: AbortSignal) =>
  withSignal(SearchService.CacheStats(), signal);
export const getUserProfile = (input: UserProfileInput, signal?: AbortSignal) =>
  withSignal(UserService.Profile(input), signal);
export const startUserList = (input: UserInput, signal?: AbortSignal) =>
  withSignal(UserService.Start(input), signal);
export const nextUserPage = (input: SearchPageInput, signal?: AbortSignal) =>
  withSignal(UserService.Next(input), signal);
export const prepareUserNotes = (input: SearchSelection) => withSignal(UserService.Prepare(input));
export const getCacheSnapshot = (signal?: AbortSignal) =>
  withSignal(CacheService.Snapshot(), signal);
export const getMonitoringView = (input: MonitoringQuery, signal?: AbortSignal) =>
  withSignal(MonitoringService.View(input), signal);
export const startCollection = (input: StartCollection) => withSignal(ParsingService.Start(input));
export const listCollections = (signal?: AbortSignal) => withSignal(ParsingService.List(), signal);
export const getCollection = (id: string, signal?: AbortSignal) =>
  withSignal(ParsingService.Get(id), signal);
export const getCollectionSources = (id: string, signal?: AbortSignal) =>
  withSignal(ParsingService.Sources(id), signal);
export const getCollectionItems = (input: CollectionItemQuery, signal?: AbortSignal) =>
  withSignal(ParsingService.Items(input), signal);
export const getCollectionOrigins = (id: string, signal?: AbortSignal) =>
  withSignal(ParsingService.Origins(id), signal);
export const pauseCollection = (id: string) => withSignal(ParsingService.Pause(id));
export const cancelCollection = (id: string) => withSignal(ParsingService.Cancel(id));
export const resumeCollection = (id: string) => withSignal(ParsingService.Resume(id));
export const retryCollection = (id: string) => withSignal(ParsingService.RetryFailed(id));
export const ensureNoteCovers = (ids: string[]) =>
  withSignal(NoteManagementService.EnsureCovers(ids));
export const clearNoteCovers = (ids: string[]) =>
  withSignal(NoteManagementService.ClearCovers(ids));
export const removeNotes = (ids: string[]) => withSignal(NoteManagementService.Remove(ids));
export const reparseNotes = async (
  note_ids: string[],
  account_id = '',
  request_id = crypto.randomUUID(),
) => {
  try {
    reparseFeedback.begin(request_id, new Set(note_ids).size);
  } catch (error) {
    reparseFeedback.reportError(error instanceof Error ? error.message : '未能创建重解析反馈');
    throw error;
  }
  try {
    const result = await withSignal(
      NoteManagementService.Reparse({ note_ids, account_id, request_id }),
    );
    reparseFeedback.accepted(
      request_id,
      (result.items || []).map((item) => item.job_id).filter(Boolean),
      (result.items || []).filter((item) => item.error).length,
    );
    return result;
  } catch (error) {
    reparseFeedback.failed(request_id, error instanceof Error ? error.message : '重解析请求失败');
    throw error;
  }
};
export const getNoteCoverStats = (signal?: AbortSignal) =>
  withSignal(NoteManagementService.CoverStats(), signal);
export const getParseDownloadDefaults = (signal?: AbortSignal) =>
  withSignal(NoteManagementService.GetDownloadDefaults(), signal);
export const saveParseDownloadDefaults = (config: DownloadConfig) =>
  withSignal(NoteManagementService.SaveDownloadDefaults(config));
export const previewConfiguredPlans = (entries: ConfiguredEntry[], signal?: AbortSignal) =>
  withSignal(DownloadService.PreviewConfiguredPlans({ entries, request_id: '' }), signal);
export const createConfiguredTasks = (entries: ConfiguredEntry[], request_id: string) =>
  withSignal(DownloadService.CreateConfiguredTasks({ entries, request_id }));

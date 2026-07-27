#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <arpa/inet.h>
#include <netinet/in.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>

@interface AppDelegate : NSObject <NSApplicationDelegate, WKScriptMessageHandler, WKNavigationDelegate>
@property(nonatomic, strong) NSTask *backend;
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) WKWebView *mainWebView;
@property(nonatomic, strong) NSWindow *oauthWindow;
@property(nonatomic, strong) WKWebView *oauthWebView;
@property(nonatomic, strong) NSFileHandle *backendLog;
@property(nonatomic, copy) NSString *backendLogPath;
@property(nonatomic, copy) NSString *backendBaseURL;
@end

@implementation AppDelegate

- (NSInteger)availableLoopbackPort {
    int socketFD = socket(AF_INET, SOCK_STREAM, 0);
    if (socketFD < 0) return 8765;

    struct sockaddr_in address;
    memset(&address, 0, sizeof(address));
    address.sin_family = AF_INET;
    address.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    address.sin_port = htons(0);

    if (bind(socketFD, (struct sockaddr *)&address, sizeof(address)) != 0) {
        close(socketFD);
        return 8765;
    }

    socklen_t addressLength = sizeof(address);
    if (getsockname(socketFD, (struct sockaddr *)&address, &addressLength) != 0) {
        close(socketFD);
        return 8765;
    }

    NSInteger port = ntohs(address.sin_port);
    close(socketFD);
    return port;
}

- (void)installMainMenu {
    NSMenu *mainMenu = [[NSMenu alloc] initWithTitle:@"MainMenu"];

    NSMenuItem *appMenuItem = [[NSMenuItem alloc] initWithTitle:@"知行股析" action:nil keyEquivalent:@""];
    NSMenu *appMenu = [[NSMenu alloc] initWithTitle:@"知行股析"];
    [appMenu addItemWithTitle:@"退出知行股析" action:@selector(terminate:) keyEquivalent:@"q"];
    appMenuItem.submenu = appMenu;
    [mainMenu addItem:appMenuItem];

    NSMenuItem *editMenuItem = [[NSMenuItem alloc] initWithTitle:@"编辑" action:nil keyEquivalent:@""];
    NSMenu *editMenu = [[NSMenu alloc] initWithTitle:@"编辑"];
    [editMenu addItemWithTitle:@"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [editMenu addItemWithTitle:@"复制" action:@selector(copy:) keyEquivalent:@"c"];
    [editMenu addItemWithTitle:@"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [editMenu addItemWithTitle:@"全选" action:@selector(selectAll:) keyEquivalent:@"a"];
    editMenuItem.submenu = editMenu;
    [mainMenu addItem:editMenuItem];

    [NSApp setMainMenu:mainMenu];
}

- (void)userContentController:(WKUserContentController *)userContentController didReceiveScriptMessage:(WKScriptMessage *)message {
    if (![message.name isEqualToString:@"openExternal"] || ![message.body isKindOfClass:[NSString class]]) return;

    NSURL *url = [NSURL URLWithString:(NSString *)message.body];
    if (!url || ![[url.scheme lowercaseString] isEqualToString:@"https"]) return;
    if ([[url.host lowercaseString] isEqualToString:@"auth.tdx.com.cn"]) {
        [self openOAuthWindow:url];
        return;
    }
    [[NSWorkspace sharedWorkspace] openURL:url];
}

- (void)openOAuthWindow:(NSURL *)url {
    if (self.oauthWindow) {
        [self.oauthWindow makeKeyAndOrderFront:nil];
        [self.oauthWebView loadRequest:[NSURLRequest requestWithURL:url]];
        return;
    }

    WKWebViewConfiguration *configuration = [[WKWebViewConfiguration alloc] init];
    configuration.websiteDataStore = [WKWebsiteDataStore defaultDataStore];
    self.oauthWebView = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
    self.oauthWebView.navigationDelegate = self;
    self.oauthWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1120, 760)
                                                   styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)
                                                     backing:NSBackingStoreBuffered
                                                       defer:NO];
    self.oauthWindow.title = @"通达信 MCP 只读授权";
    self.oauthWindow.minSize = NSMakeSize(900, 640);
    self.oauthWindow.releasedWhenClosed = NO;
    self.oauthWindow.contentView = self.oauthWebView;
    [self.oauthWindow center];
    [self.oauthWindow makeKeyAndOrderFront:nil];
    [self.oauthWebView loadRequest:[NSURLRequest requestWithURL:url]];
}

- (NSDictionary<NSString *, NSString *> *)oauthParametersFromURL:(NSURL *)url {
    NSMutableDictionary<NSString *, NSString *> *parameters = [NSMutableDictionary dictionary];
    NSMutableArray<NSURL *> *candidates = [NSMutableArray arrayWithObject:url];
    for (NSUInteger index = 0; index < candidates.count && index < 3; index++) {
        NSURLComponents *components = [NSURLComponents componentsWithURL:candidates[index] resolvingAgainstBaseURL:NO];
        for (NSURLQueryItem *item in components.queryItems ?: @[]) {
            if (([item.name isEqualToString:@"code"] || [item.name isEqualToString:@"state"] ||
                 [item.name isEqualToString:@"error"] || [item.name isEqualToString:@"error_description"]) && item.value.length > 0) {
                parameters[item.name] = item.value;
            }
            if (([item.name isEqualToString:@"url"] || [item.name isEqualToString:@"redirect_uri"] ||
                 [item.name isEqualToString:@"callback"]) && item.value.length > 0) {
                NSURL *nested = [NSURL URLWithString:item.value];
                if (nested) [candidates addObject:nested];
            }
        }
        if (components.fragment.length > 0) {
            NSURLComponents *fragment = [NSURLComponents componentsWithString:[@"http://localhost/?" stringByAppendingString:components.fragment]];
            for (NSURLQueryItem *item in fragment.queryItems ?: @[]) {
                if (([item.name isEqualToString:@"code"] || [item.name isEqualToString:@"state"] ||
                     [item.name isEqualToString:@"error"] || [item.name isEqualToString:@"error_description"]) && item.value.length > 0) {
                    parameters[item.name] = item.value;
                }
            }
        }
    }
    return parameters;
}

- (void)showOAuthError:(NSString *)message {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSAlert *alert = [[NSAlert alloc] init];
        alert.alertStyle = NSAlertStyleWarning;
        alert.messageText = @"通达信 MCP 连接失败";
        alert.informativeText = message.length > 0 ? message : @"授权结果未包含可用的回调信息，请关闭窗口后重试。";
        if (self.oauthWindow) {
            [alert beginSheetModalForWindow:self.oauthWindow completionHandler:nil];
        } else {
            [alert runModal];
        }
    });
}

- (void)completeOAuthWithParameters:(NSDictionary<NSString *, NSString *> *)parameters {
    NSURLComponents *callback = [NSURLComponents componentsWithString:[self.backendBaseURL stringByAppendingString:@"/api/mcp/oauth/callback"]];
    NSMutableArray<NSURLQueryItem *> *items = [NSMutableArray array];
    for (NSString *name in @[@"code", @"state", @"error", @"error_description"]) {
        NSString *value = parameters[name];
        if (value.length > 0) [items addObject:[NSURLQueryItem queryItemWithName:name value:value]];
    }
    callback.queryItems = items;
    if (!callback.URL || parameters[@"state"].length == 0 || (parameters[@"code"].length == 0 && parameters[@"error"].length == 0)) {
        [self showOAuthError:@"授权结果缺少 code/state，无法安全完成本地连接。"];
        return;
    }

    NSMutableURLRequest *request = [NSMutableURLRequest requestWithURL:callback.URL];
    request.timeoutInterval = 20;
    NSURLSessionDataTask *task = [[NSURLSession sharedSession] dataTaskWithRequest:request completionHandler:^(NSData *data, NSURLResponse *response, NSError *error) {
        NSInteger status = [(NSHTTPURLResponse *)response statusCode];
        if (error || status < 200 || status >= 300) {
            NSString *responseText = data.length > 0 ? [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] : @"";
            NSString *message = error.localizedDescription ?: responseText;
            [self showOAuthError:message];
            return;
        }
        dispatch_async(dispatch_get_main_queue(), ^{
            // Keep the OAuth window alive. Releasing it while AppKit is committing
            // the close animation can crash on newer macOS versions.
            [self.oauthWindow orderOut:nil];
            [self.window makeKeyAndOrderFront:nil];
            [self.mainWebView evaluateJavaScript:@"window.dispatchEvent(new CustomEvent('mcp-oauth-complete', { detail: { providerId: 'tdx_mcp' } }))" completionHandler:nil];
        });
    }];
    [task resume];
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)navigationAction decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    if (webView != self.oauthWebView) {
        decisionHandler(WKNavigationActionPolicyAllow);
        return;
    }
    NSURL *url = navigationAction.request.URL;
    NSString *scheme = [url.scheme lowercaseString];
    if (!url || [scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"] || [scheme isEqualToString:@"about"] || [scheme isEqualToString:@"data"]) {
        decisionHandler(WKNavigationActionPolicyAllow);
        return;
    }

    decisionHandler(WKNavigationActionPolicyCancel);
    NSDictionary<NSString *, NSString *> *parameters = [self oauthParametersFromURL:url];
    if (parameters[@"state"].length == 0) {
        [self showOAuthError:@"通达信返回了客户端协议，但其中没有 OAuth state，已拒绝继续。"];
        return;
    }
    [self completeOAuthWithParameters:parameters];
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    NSURL *resources = [[NSBundle mainBundle] resourceURL];
    NSURL *executableDirectory = [[[NSBundle mainBundle] executableURL] URLByDeletingLastPathComponent];
    NSURL *support = [[[[NSFileManager defaultManager] URLsForDirectory:NSApplicationSupportDirectory inDomains:NSUserDomainMask] firstObject] URLByAppendingPathComponent:@"ZhixingStockAnalysis" isDirectory:YES];
    [[NSFileManager defaultManager] createDirectoryAtURL:support withIntermediateDirectories:YES attributes:nil error:nil];

    NSInteger backendPort = [self availableLoopbackPort];
    NSString *backendAddress = [NSString stringWithFormat:@"127.0.0.1:%ld", (long)backendPort];
    self.backendBaseURL = [NSString stringWithFormat:@"http://%@", backendAddress];

    self.backend = [[NSTask alloc] init];
    self.backend.executableURL = [executableDirectory URLByAppendingPathComponent:@"stock-analysis-backend"];
    self.backend.arguments = @[
        @"-addr", backendAddress,
        @"-db", [[support URLByAppendingPathComponent:@"app.db"] path],
        @"-migrations", [[resources URLByAppendingPathComponent:@"migrations"] path],
        @"-python", @"/usr/bin/python3",
        @"-sidecar", [[resources URLByAppendingPathComponent:@"analysis/sidecar.py"] path],
        @"-frontend-dir", [[resources URLByAppendingPathComponent:@"frontend"] path],
        @"-no-demo"
    ];
    self.backendLogPath = [[support URLByAppendingPathComponent:@"backend.log"] path];
    if (![[NSFileManager defaultManager] fileExistsAtPath:self.backendLogPath]) {
        [[NSFileManager defaultManager] createFileAtPath:self.backendLogPath contents:nil attributes:nil];
    }
    self.backendLog = [NSFileHandle fileHandleForWritingAtPath:self.backendLogPath];
    [self.backendLog seekToEndOfFile];
    self.backend.standardOutput = self.backendLog;
    self.backend.standardError = self.backendLog;
    NSError *launchError = nil;
    BOOL launched = [self.backend launchAndReturnError:&launchError];

    [self installMainMenu];
    WKWebViewConfiguration *webConfiguration = [[WKWebViewConfiguration alloc] init];
    [webConfiguration.userContentController addScriptMessageHandler:self name:@"openExternal"];
    WKWebView *webView = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:webConfiguration];
    self.mainWebView = webView;
    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1440, 900)
                                               styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)
                                                 backing:NSBackingStoreBuffered
                                                   defer:NO];
    self.window.title = @"知行股析";
    self.window.minSize = NSMakeSize(1180, 720);
    self.window.contentView = webView;
    [self.window center];
    [self.window makeKeyAndOrderFront:nil];
    if (launched) {
        [self loadAppWhenBackendReady:webView attempt:0];
    } else {
        [self showBackendError:webView message:launchError.localizedDescription ?: @"无法启动本地服务"];
    }
}

- (void)loadAppWhenBackendReady:(WKWebView *)webView attempt:(NSInteger)attempt {
    NSURL *healthURL = [NSURL URLWithString:[self.backendBaseURL stringByAppendingString:@"/health"]];
    NSMutableURLRequest *request = [NSMutableURLRequest requestWithURL:healthURL];
    request.timeoutInterval = 0.8;
    NSURLSessionDataTask *task = [[NSURLSession sharedSession] dataTaskWithRequest:request completionHandler:^(NSData *data, NSURLResponse *response, NSError *error) {
        NSInteger status = [(NSHTTPURLResponse *)response statusCode];
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!error && status == 200) {
                [webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:self.backendBaseURL]]];
                return;
            }
            if (!self.backend.running) {
                [self showBackendError:webView message:@"本地服务已提前退出，请查看诊断日志"];
                return;
            }
            if (attempt < 40) {
                dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.25 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
                    [self loadAppWhenBackendReady:webView attempt:attempt + 1];
                });
                return;
            }
            [self showBackendError:webView message:@"本地服务在 10 秒内未通过健康检查"];
        });
    }];
    [task resume];
}

- (void)showBackendError:(WKWebView *)webView message:(NSString *)message {
    NSString *html = [NSString stringWithFormat:
        @"<!doctype html><meta charset='utf-8'><style>body{font-family:-apple-system;padding:48px;color:#1f2937}h2{margin:0 0 12px}p{line-height:1.7}code{background:#f3f4f6;padding:3px 6px;border-radius:4px}</style>"
         "<h2>本地服务启动失败</h2><p>%@</p><p>诊断日志：<code>%@</code></p><p>退出应用后重新打开；若仍失败，请保留该日志。</p>",
        message, self.backendLogPath ?: @"~/Library/Application Support/ZhixingStockAnalysis/backend.log"];
    [webView loadHTMLString:html baseURL:nil];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }
- (void)applicationWillTerminate:(NSNotification *)notification {
    if (self.backend.running) [self.backend terminate];
    [self.backendLog closeFile];
}

@end

int main(int argc, const char * argv[]) {
    @autoreleasepool {
        NSApplication *application = [NSApplication sharedApplication];
        AppDelegate *delegate = [[AppDelegate alloc] init];
        application.delegate = delegate;
        [application setActivationPolicy:NSApplicationActivationPolicyRegular];
        [application run];
    }
    return 0;
}

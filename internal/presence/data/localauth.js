// Run by osascript -l JavaScript. argv[0] is the reason shown in the sheet,
// argv[1] the number of seconds to wait. Prints granted, denied, timeout or
// unavailable. Anything else the caller reads as unavailable.
ObjC.import('Foundation');
ObjC.import('LocalAuthentication');

function run(argv) {
  var policy = 2; // LAPolicyDeviceOwnerAuthentication: biometry or the account password
  var ctx = $.LAContext.alloc.init;
  var probe = Ref();
  if (!ctx.canEvaluatePolicyError(policy, probe)) {
    return 'unavailable';
  }
  var state = 'pending';
  ctx.evaluatePolicyLocalizedReasonReply(policy, argv[0], function (ok, err) {
    if (ok) {
      state = 'granted';
      return;
    }
    // LAErrorAuthenticationFailed -1, UserCancel -2, SystemCancel -4, AppCancel -9.
    // Any other error (no screen, not interactive, no password set) means the
    // prompt could not be shown: the next provider may still work.
    var code = err ? Number(err.code) : 0;
    state = (code === -1 || code === -2 || code === -4 || code === -9) ? 'denied' : 'unavailable';
  });
  var end = $.NSDate.dateWithTimeIntervalSinceNow(Number(argv[1]));
  while (state === 'pending' && $.NSDate.date.compare(end) < 0) {
    $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.2));
  }
  if (state === 'pending') {
    ctx.invalidate;
    return 'timeout';
  }
  return state;
}

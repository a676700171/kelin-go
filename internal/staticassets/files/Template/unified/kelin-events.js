(function (global) {
    if (typeof global.doane !== 'undefined') return;

    if (typeof global.isUndefined === 'undefined') {
        global.isUndefined = function isUndefined(variable) {
            return typeof variable == 'undefined' ? true : false;
        };
    }

    if (typeof global.getEvent === 'undefined') {
        // Keep this non-strict: the original fallback walks caller/arguments.
        global.getEvent = function () {
            if (document.all) return window.event;
            func = getEvent.caller;
            while (func != null) {
                var arg0 = func.arguments[0];
                if (arg0) {
                    if ((arg0.constructor == Event || arg0.constructor == MouseEvent) ||
                        (typeof arg0 == 'object' && arg0.preventDefault && arg0.stopPropagation)) {
                        return arg0;
                    }
                }
                func = func.caller;
            }
            return null;
        };
    }

    global.doane = function doane(event, preventDefault, stopPropagation) {
        var preventDefault = isUndefined(preventDefault) ? 1 : preventDefault;
        var stopPropagation = isUndefined(stopPropagation) ? 1 : stopPropagation;
        // e and func are intentionally the original observable global writes.
        e = event ? event : window.event;
        if (!e) e = getEvent();
        if (!e) return null;
        if (preventDefault) {
            if (e.preventDefault) e.preventDefault();
            else e.returnValue = false;
        }
        if (stopPropagation) {
            if (e.stopPropagation) e.stopPropagation();
            else e.cancelBubble = true;
        }
        return e;
    };
})(window);

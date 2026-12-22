// Streaming API (CometD) client for Thunder apps hosted on Visualforce pages.
//
// lightning/empApi is available only to Lightning components, so a Visualforce
// page subscribes to platform events itself: it long-polls the org's /cometd
// endpoint with the page's session ID. This file ships in the app's static
// resource. The page creates one client and assigns its subscribe and
// unsubscribe functions to globalThis.thunderSubscribe and
// globalThis.thunderUnsubscribe, the functions api.Subscribe calls.
(function (root) {
	"use strict";

	var MAX_RETRY_DELAY = 60000;

	// createClient returns { subscribe, unsubscribe }.
	//
	// options.url is the CometD endpoint, such as "/cometd/58.0".
	// options.sessionId is the Salesforce session ID sent with each request.
	// options.fetch, options.retryDelay and options.requestTimeout replace the
	// defaults in tests.
	function createClient(options) {
		var url = options.url;
		var sessionId = options.sessionId;
		var fetchFn = options.fetch || root.fetch.bind(root);
		var baseRetryDelay = options.retryDelay === undefined ? 5000 : options.retryDelay;
		// The server holds a connect request for up to 110 seconds.
		var requestTimeout = options.requestTimeout === undefined ? 130000 : options.requestTimeout;

		var clientId = null;
		var handshaking = null;
		var polling = false;
		var failures = 0;
		var nextMessageId = 0;
		// channel -> { channel, replayId, lastReplayId, entries, clientId, request }
		var channels = new Map();

		function sleep(ms) {
			return new Promise(function (resolve) { setTimeout(resolve, ms); });
		}

		function describe(err) {
			return (err && err.message) || String(err);
		}

		function post(message) {
			message.id = String(++nextMessageId);
			var controller = typeof AbortController === "function" ? new AbortController() : null;
			var timer = controller ? setTimeout(function () { controller.abort(); }, requestTimeout) : null;
			return fetchFn(url, {
				method: "POST",
				credentials: "same-origin",
				headers: {
					"Content-Type": "application/json",
					"Authorization": "OAuth " + sessionId
				},
				body: JSON.stringify([message]),
				signal: controller ? controller.signal : undefined
			}).then(function (response) {
				if (!response.ok) {
					return response.text().then(function (text) {
						throw new Error("Streaming API request failed with HTTP " + response.status + ": " + text.slice(0, 500));
					});
				}
				return response.json();
			}).then(function (replies) {
				clearTimeout(timer);
				return Array.isArray(replies) ? replies : [];
			}, function (err) {
				clearTimeout(timer);
				throw err;
			});
		}

		// metaReply returns the reply to a request on a /meta channel, and fails
		// when the server refused the request.
		function metaReply(replies, channel) {
			var reply = replies.find(function (r) { return r.channel === channel; });
			if (!reply) {
				throw new Error("The Streaming API sent no reply on " + channel);
			}
			if (!reply.successful) {
				throw new Error(reply.error || (channel + " was refused"));
			}
			return reply;
		}

		function handshake() {
			if (clientId) {
				return Promise.resolve();
			}
			if (!handshaking) {
				handshaking = post({
					channel: "/meta/handshake",
					version: "1.0",
					minimumVersion: "1.0",
					supportedConnectionTypes: ["long-polling"],
					ext: { replay: true }
				}).then(function (replies) {
					clientId = metaReply(replies, "/meta/handshake").clientId;
					handshaking = null;
				}, function (err) {
					handshaking = null;
					throw err;
				});
			}
			return handshaking;
		}

		// subscribeChannel asks the server for the channel's events on the current
		// client. After a new handshake it resumes after the last event received.
		// It sends one request per client ID, however many callers ask.
		function subscribeChannel(state) {
			if (state.clientId === clientId) {
				return state.request;
			}
			var replay = {};
			replay[state.channel] = state.lastReplayId === undefined ? state.replayId : state.lastReplayId;
			state.clientId = clientId;
			state.request = post({
				channel: "/meta/subscribe",
				clientId: clientId,
				subscription: state.channel,
				ext: { replay: replay }
			}).then(function (replies) {
				metaReply(replies, "/meta/subscribe");
			});
			return state.request;
		}

		function reportTo(state, err) {
			var text = describe(err);
			state.entries.forEach(function (entry) { entry.onError(text); });
		}

		function reportToAll(err) {
			channels.forEach(function (state) { reportTo(state, err); });
		}

		function dispatch(message) {
			var state = channels.get(message.channel);
			if (!state) {
				return;
			}
			var replayId = message.data && message.data.event && message.data.event.replayId;
			if (typeof replayId === "number") {
				state.lastReplayId = replayId;
			}
			var text = JSON.stringify({ channel: message.channel, data: message.data });
			state.entries.forEach(function (entry) { entry.onMessage(text); });
		}

		// restore handshakes again and re-subscribes every channel. A channel the
		// server now refuses is reported to its subscribers; the others continue.
		function restore() {
			return handshake().then(function () {
				var pending = [];
				channels.forEach(function (state) {
					pending.push(subscribeChannel(state).catch(function (err) { reportTo(state, err); }));
				});
				return Promise.all(pending);
			});
		}

		// connectOnce sends one long-poll request and handles its response. It
		// resolves to the number of milliseconds the server asked the client to
		// wait before the next request.
		function connectOnce() {
			var id = clientId;
			return post({
				channel: "/meta/connect",
				clientId: id,
				connectionType: "long-polling"
			}).then(function (replies) {
				var connect = null;
				replies.forEach(function (reply) {
					if (reply.channel === "/meta/connect") {
						connect = reply;
					} else if (reply.channel && reply.channel.indexOf("/meta/") !== 0) {
						dispatch(reply);
					}
				});
				if (!connect) {
					throw new Error("The Streaming API sent no reply on /meta/connect");
				}
				var advice = connect.advice || {};
				var dropped = !connect.successful || advice.reconnect === "handshake" || advice.reconnect === "none";
				if (dropped && clientId === id) {
					// The server no longer knows this client. The next pass of
					// the loop handshakes and re-subscribes.
					clientId = null;
					if (!connect.successful && advice.reconnect === "none") {
						throw new Error(connect.error || "The Streaming API closed the connection");
					}
				}
				return advice.interval > 0 ? advice.interval : 0;
			});
		}

		// poll long-polls for events while any channel is subscribed. One loop
		// serves every subscription on the page.
		function poll() {
			if (polling) {
				return;
			}
			polling = true;
			function step() {
				if (channels.size === 0) {
					polling = false;
					return;
				}
				var work = clientId ? connectOnce() : restore().then(function () { return 0; });
				work.then(function (interval) {
					failures = 0;
					return interval > 0 ? sleep(interval) : undefined;
				}, function (err) {
					if (channels.size === 0) {
						return undefined;
					}
					reportToAll(err);
					var delay = Math.min(baseRetryDelay * Math.pow(2, failures), MAX_RETRY_DELAY);
					failures++;
					return sleep(delay);
				}).then(step);
			}
			step();
		}

		// subscribe starts delivering the channel's events. onMessage receives
		// each message as a JSON string; onError receives a description of each
		// connection problem. It resolves, once the server accepts the
		// subscription, to a handle for unsubscribe.
		//
		// Subscriptions to the same channel share one server subscription, so the
		// replayId of the first one decides where the channel starts.
		function subscribe(channel, replayId, onMessage, onError) {
			var entry = { channel: channel, onMessage: onMessage, onError: onError };
			var state = channels.get(channel);
			if (!state) {
				state = { channel: channel, replayId: replayId, entries: new Set() };
				channels.set(channel, state);
			}
			// The entry is added before the request so that an event arriving
			// right after the server accepts the subscription is not dropped.
			state.entries.add(entry);
			return handshake().then(function () {
				return subscribeChannel(state);
			}).then(function () {
				poll();
				return entry;
			}, function (err) {
				remove(entry, false);
				throw err;
			});
		}

		function remove(entry, tellServer) {
			var state = channels.get(entry.channel);
			if (!state || !state.entries.delete(entry) || state.entries.size > 0) {
				return Promise.resolve();
			}
			channels.delete(entry.channel);
			var id = clientId;
			if (!id) {
				return Promise.resolve();
			}
			var requests = [];
			if (tellServer) {
				requests.push(post({ channel: "/meta/unsubscribe", clientId: id, subscription: entry.channel }));
			}
			if (channels.size === 0) {
				// Disconnecting makes the server answer the waiting connect
				// request, which ends the poll loop.
				clientId = null;
				requests.push(post({ channel: "/meta/disconnect", clientId: id }));
			}
			return Promise.all(requests.map(function (request) {
				return request.catch(function () {});
			})).then(function () {});
		}

		function unsubscribe(entry) {
			if (!entry) {
				return Promise.resolve();
			}
			return remove(entry, true);
		}

		return { subscribe: subscribe, unsubscribe: unsubscribe };
	}

	root.thunderCometd = { createClient: createClient };
})(typeof globalThis !== "undefined" ? globalThis : this);

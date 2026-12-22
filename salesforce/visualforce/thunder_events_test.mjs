// Tests for thunder_events.js, run by `go test ./salesforce` when node is
// installed, or directly with `node --test salesforce/visualforce`.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import './thunder_events.js';

const { createClient } = globalThis.thunderCometd;

// fakeServer answers CometD requests the way the Streaming API does. Connect
// requests wait until the test answers them with deliver().
function fakeServer() {
	const server = {
		requests: [],
		headers: [],
		urls: [],
		pendingConnects: [],
		heldConnects: new Set(),
		refused: {},
		failConnects: 0,
		httpStatus: 200,
		clients: 0
	};
	const ok = (replies) => ({
		ok: true,
		status: 200,
		json: () => Promise.resolve(replies),
		text: () => Promise.resolve(JSON.stringify(replies))
	});
	server.fetch = (url, init) => {
		const [message] = JSON.parse(init.body);
		server.urls.push(url);
		server.headers.push(init.headers);
		server.requests.push(message);
		return new Promise((resolve, reject) => {
			if (server.httpStatus !== 200) {
				resolve({ ok: false, status: server.httpStatus, text: () => Promise.resolve('Unauthorized') });
				return;
			}
			const reply = (fields) => resolve(ok([{ channel: message.channel, ...fields }]));
			switch (message.channel) {
				case '/meta/handshake':
					reply({ successful: true, clientId: 'client-' + ++server.clients });
					break;
				case '/meta/subscribe':
					if (server.refused[message.subscription]) {
						reply({ successful: false, error: server.refused[message.subscription] });
					} else {
						reply({ successful: true, subscription: message.subscription });
					}
					break;
				case '/meta/connect':
					if (server.failConnects > 0) {
						server.failConnects--;
						reject(new Error('network down'));
						break;
					}
					{
						const held = {
							message,
							respond: (replies) => {
								server.heldConnects.delete(held);
								resolve(ok(replies));
							}
						};
						server.heldConnects.add(held);
						server.pendingConnects.push(held);
					}
					break;
				case '/meta/disconnect':
					// Disconnecting answers the client's held connect request.
					server.heldConnects.forEach((held) => {
						if (held.message.clientId === message.clientId) {
							held.respond([{ channel: '/meta/connect', successful: true, advice: { reconnect: 'none' } }]);
						}
					});
					server.pendingConnects = server.pendingConnects.filter((held) => server.heldConnects.has(held));
					reply({ successful: true });
					break;
				default:
					reply({ successful: true });
			}
		});
	};
	// waitForConnect resolves to the next connect request the client is holding.
	server.waitForConnect = async () => {
		for (let i = 0; i < 200; i++) {
			if (server.pendingConnects.length > 0) {
				return server.pendingConnects.shift();
			}
			await new Promise((resolve) => setTimeout(resolve, 5));
		}
		throw new Error('the client sent no connect request');
	};
	// deliver answers the held connect request with events and a connect reply.
	server.deliver = async (events, connectReply = { successful: true }) => {
		const pending = await server.waitForConnect();
		pending.respond([...events, { channel: '/meta/connect', ...connectReply }]);
	};
	server.sent = (channel) => server.requests.filter((message) => message.channel === channel);
	return server;
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 30));

function event(channel, replayId, payload = {}) {
	return { channel, data: { schema: 'abc', payload, event: { replayId } } };
}

function newClient(server) {
	return createClient({ url: '/cometd/58.0', sessionId: 'SESSION', fetch: server.fetch, retryDelay: 1 });
}

test('subscribe handshakes, subscribes with the replay ID and delivers events as JSON', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const messages = [];

	const handle = await client.subscribe('/event/Order__e', -2, (m) => messages.push(m), () => {});
	assert.deepEqual(server.requests.slice(0, 2).map((m) => m.channel), ['/meta/handshake', '/meta/subscribe']);
	assert.equal(server.urls[0], '/cometd/58.0');
	assert.equal(server.headers[0].Authorization, 'OAuth SESSION');
	assert.deepEqual(server.requests[0].ext, { replay: true });
	assert.equal(server.requests[1].clientId, 'client-1');
	assert.deepEqual(server.requests[1].ext, { replay: { '/event/Order__e': -2 } });

	await server.deliver([event('/event/Order__e', 7, { Name__c: 'first' })]);
	await settle();
	assert.equal(messages.length, 1);
	assert.deepEqual(JSON.parse(messages[0]), event('/event/Order__e', 7, { Name__c: 'first' }));

	await client.unsubscribe(handle);
});

test('a refused subscription rejects with the server error and disconnects', async () => {
	const server = fakeServer();
	server.refused['/event/Missing__e'] = '403:denied_by_security_policy:create_denied';
	const client = newClient(server);

	await assert.rejects(
		client.subscribe('/event/Missing__e', -1, () => {}, () => {}),
		/create_denied/
	);
	await settle();
	assert.equal(server.sent('/meta/connect').length, 0);
	assert.equal(server.sent('/meta/disconnect').length, 1);
});

test('a failed handshake rejects with the HTTP status', async () => {
	const server = fakeServer();
	server.httpStatus = 401;
	const client = newClient(server);

	await assert.rejects(client.subscribe('/event/Order__e', -1, () => {}, () => {}), /HTTP 401: Unauthorized/);
});

test('a dropped client handshakes again and resumes after the last event', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const messages = [];
	const handle = await client.subscribe('/event/Order__e', -1, (m) => messages.push(JSON.parse(m)), () => {});

	await server.deliver([event('/event/Order__e', 41)]);
	await server.deliver([], { successful: false, error: '403::Unknown client', advice: { reconnect: 'handshake' } });
	await server.deliver([event('/event/Order__e', 42)]);
	await settle();

	assert.equal(server.sent('/meta/handshake').length, 2);
	const subscribes = server.sent('/meta/subscribe');
	assert.equal(subscribes.length, 2);
	assert.equal(subscribes[1].clientId, 'client-2');
	assert.deepEqual(subscribes[1].ext, { replay: { '/event/Order__e': 41 } });
	assert.deepEqual(messages.map((m) => m.data.event.replayId), [41, 42]);

	await client.unsubscribe(handle);
});

test('a failed connect request is reported and retried', async () => {
	const server = fakeServer();
	server.failConnects = 2;
	const client = newClient(server);
	const messages = [];
	const errors = [];
	const handle = await client.subscribe('/event/Order__e', -1, (m) => messages.push(m), (e) => errors.push(e));

	await server.deliver([event('/event/Order__e', 1)]);
	await settle();
	assert.deepEqual(errors, ['network down', 'network down']);
	assert.equal(messages.length, 1);
	assert.equal(server.sent('/meta/handshake').length, 1);

	await client.unsubscribe(handle);
});

test('a connection the server closes is reported before the next handshake', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const errors = [];
	const handle = await client.subscribe('/event/Order__e', -1, () => {}, (e) => errors.push(e));

	await server.deliver([], { successful: false, error: '401::Authentication invalid', advice: { reconnect: 'none' } });
	await server.waitForConnect();
	assert.deepEqual(errors, ['401::Authentication invalid']);
	assert.equal(server.sent('/meta/handshake').length, 2);

	await client.unsubscribe(handle);
});

test('a channel refused after a new handshake is reported to its subscribers only', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const orderErrors = [];
	const invoiceErrors = [];
	const order = await client.subscribe('/event/Order__e', -1, () => {}, (e) => orderErrors.push(e));
	const invoice = await client.subscribe('/event/Invoice__e', -1, () => {}, (e) => invoiceErrors.push(e));

	server.refused['/event/Invoice__e'] = '403::denied';
	await server.deliver([], { successful: false, error: '403::Unknown client', advice: { reconnect: 'handshake' } });
	await server.waitForConnect();
	assert.deepEqual(orderErrors, []);
	assert.deepEqual(invoiceErrors, ['403::denied']);

	await client.unsubscribe(order);
	await client.unsubscribe(invoice);
});

test('subscriptions share one client, and a channel shares one server subscription', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const first = [];
	const second = [];
	const other = [];
	const [a, b, c] = await Promise.all([
		client.subscribe('/event/Order__e', -1, (m) => first.push(m), () => {}),
		client.subscribe('/event/Order__e', -1, (m) => second.push(m), () => {}),
		client.subscribe('/event/Invoice__e', -1, (m) => other.push(m), () => {})
	]);
	assert.equal(server.sent('/meta/handshake').length, 1);
	assert.deepEqual(server.sent('/meta/subscribe').map((m) => m.subscription), ['/event/Order__e', '/event/Invoice__e']);

	await server.deliver([event('/event/Order__e', 1), event('/event/Invoice__e', 9)]);
	await settle();
	assert.deepEqual([first.length, second.length, other.length], [1, 1, 1]);

	await client.unsubscribe(a);
	assert.equal(server.sent('/meta/unsubscribe').length, 0);
	await server.deliver([event('/event/Order__e', 2)]);
	await settle();
	assert.deepEqual([first.length, second.length], [1, 2]);

	await client.unsubscribe(b);
	assert.deepEqual(server.sent('/meta/unsubscribe').map((m) => m.subscription), ['/event/Order__e']);
	assert.equal(server.sent('/meta/disconnect').length, 0);

	await client.unsubscribe(c);
	assert.equal(server.sent('/meta/disconnect').length, 1);
	await settle();
	const connects = server.sent('/meta/connect').length;
	await settle();
	assert.equal(server.sent('/meta/connect').length, connects, 'polling stops after the last unsubscribe');
	assert.equal(server.pendingConnects.length, 0);
});

test('subscribing again after the last unsubscribe uses a new client', async () => {
	const server = fakeServer();
	const client = newClient(server);
	const messages = [];
	const first = await client.subscribe('/event/Order__e', -1, () => {}, () => {});
	await server.waitForConnect();
	await client.unsubscribe(first);

	const second = await client.subscribe('/event/Order__e', -1, (m) => messages.push(m), () => {});
	await server.deliver([event('/event/Order__e', 3)]);
	await settle();
	assert.equal(server.sent('/meta/handshake').length, 2);
	assert.equal(messages.length, 1);

	await client.unsubscribe(second);
	await client.unsubscribe(second);
	await client.unsubscribe(undefined);
});

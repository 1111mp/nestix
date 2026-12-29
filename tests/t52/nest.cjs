require('reflect-metadata');
const assert = require('node:assert/strict');
const { Controller, Get, Module, Query, UseFilters, UseGuards,
  UseInterceptors, ForbiddenException } = require('@nestjs/common');
const { NestFactory } = require('@nestjs/core');
const { tap } = require('rxjs');
const cases = require('./cases.json');

// One app per filter configuration. Requests are deliberately sequential.
async function run(level) {
  let scenario, response, trace, writes, ends;
  function step(name) {
    trace.push(name);
    if (scenario === name) throw new Error('private');
  }
  function filter(layer) {
    return {
      catch(error, host) {
        trace.push(layer);
        const res = host.switchToHttp().getResponse();
        if (res.headersSent) return;
        res.status(error instanceof ForbiddenException ? 403 : 409).json({ code: layer });
      },
    };
  }
  class Middleware {
    use(req, res, next) {
      response = res;
      const write = res.write;
      res.write = function (...args) {
        writes++;
        return write.apply(this, args);
      };
      const end = res.end;
      res.end = function (...args) {
        if (args[0] != null) writes++;
        ends++;
        return end.apply(this, args);
      };
      step('middleware');
      next();
    }
  }
  class Probe {
    handle(input) {
      step('controller');
      if (scenario === 'written') {
        trace.push('write');
        response.status(202).send('first');
        throw new Error('private');
      }
      return { code: 'ok' };
    }
  }
  Controller('probe')(Probe);
  const method = [Probe.prototype, 'handle', Object.getOwnPropertyDescriptor(Probe.prototype, 'handle')];
  Get()(...method);
  Query({ transform(value) { step('pipe'); return value; } })(Probe.prototype, 'handle', 0);
  UseGuards({ canActivate() { step('guard'); return scenario !== 'deny'; } })(Probe);
  UseInterceptors({
    intercept(ctx, next) {
      step('pre');
      return next.handle().pipe(tap(() => step('post')));
    },
  })(Probe);
  if (level !== 'global') UseFilters(filter('class'))(Probe);
  if (level === 'method') UseFilters(filter('method'))(...method);
  class Root {
    configure(consumer) { consumer.apply(Middleware).forRoutes(Probe); }
  }
  Module({ controllers: [Probe] })(Root);
  const app = await NestFactory.create(Root, { logger: false, abortOnError: false });
  try {
    app.useGlobalFilters(filter('global'));
    await app.listen(0, '127.0.0.1');
    for (const test of cases) {
      scenario = test.name;
      trace = [];
      writes = ends = 0;
      const res = await fetch(await app.getUrl() + '/probe', { signal: AbortSignal.timeout(5000) });
      const body = await res.text();
      const actual = { trace: trace.join(' '), status: res.status, body, writes, ends };
      console.log(JSON.stringify({ level, scenario, ...actual }));
      const hit = scenario === 'middleware' ? 'global' : level;
      const ok = scenario === 'ok';
      const written = scenario === 'written';
      assert.deepEqual(actual, {
        trace: ok ? test.trace : test.trace + ' ' + hit,
        status: ok ? 200 : written ? 202 : scenario === 'deny' ? 403 : 409,
        body: written ? 'first' : JSON.stringify({ code: ok ? 'ok' : hit }),
        writes: 1, ends: 1,
      });
    }
  } finally {
    await app.close();
  }
}

(async () => {
  for (const level of ['global', 'method', 'class']) await run(level);
})().catch(error => { console.error(error); process.exitCode = 1; });

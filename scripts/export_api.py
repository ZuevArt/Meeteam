"""Export the implemented HTTP route inventory as an OpenAPI 3.1 contract."""
import json, re
from pathlib import Path
obj=lambda props, required=(): {'type':'object','properties':props,**({'required':list(required)} if required else {})}
s=lambda **kw: {'type':'string',**kw}
ref=lambda name: {'$ref':f'#/components/schemas/{name}'}
array=lambda item: {'type':'array','items':item}
profile=obj({k:s() for k in ['name','role','experience','description','contact']}|{'skills':array(s())},['name','skills'])
schemas={
 'Error':obj({'code':s(),'message':s(),'request_id':s()},['code','message']),
 'Profile':profile,
 'Opening':obj({'role':s(),'places':{'type':'integer','minimum':1,'maximum':100}},['role','places']),
 'RecruitmentVacancy':obj({'id':s(),'role':s(),'tasks':s(maxLength=3000),'skills':array(s())},['role']),
 'TeamInput':obj({k:s() for k in ['name','description','requirements','captain_role','event_id']}|{'deadline':s(format='date-time'),'openings':array(ref('Opening')),'vacancies':array(ref('RecruitmentVacancy')),'publish':{'const':True,'deprecated':True,'description':'Только совместимость старых клиентов. Команды создаются сразу активными, false отклоняется.'},'team_allowed':{'type':'boolean'}},['name','description','requirements','captain_role','event_id','deadline','team_allowed']),
 'Event':obj({k:s() for k in ['id','source_id','source_name','source_event_id','title','description','summary','organizer','prize_pool','prize_status','format','official_url','source_url','image_url']}|{k:{'type':['string','null'],'format':'date-time'} for k in ['start_at','end_at','registration_start_at','registration_deadline_at','listing_expires_at','first_seen_at','last_seen_at']}|{'tags':array(s()),'start_precision':s(enum=['date','datetime','month'])},['title','official_url','start_precision']),
 'PublicEvent':obj({k:s() for k in ['id','title','description','summary','organizer','prize_pool','prize_status','format','official_url','image_url']}|{k:{'type':['string','null'],'format':'date-time'} for k in ['start_at','end_at','registration_start_at','registration_deadline_at','last_seen_at']}|{'tags':array(s()),'start_precision':s(enum=['date','datetime','month'])}),
 'Application':obj({'id':s(),'team_id':s(),'event_id':s(),'roles':array(s()),'message':s(),'selected_role':{'type':['string','null']},'offered_until':{'type':['string','null'],'format':'date-time'},'status':s(enum=['pending','offered','accepted','rejected','withdrawn','expired','closed','team_cancelled','event_ended']),'reason':s()}),
 'User':obj({'id':s(),'email':s(format='email'),'role':s(enum=['user','admin']),'csrf':s()}),
 'EventPage':obj({'events':array(ref('PublicEvent')),'count':{'type':'integer'},'offset':{'type':'integer'},'limit':{'type':'integer'}}),
}
paths={}
for file in sorted(Path('internal/prototype').glob('*.go')):
 if file.name.endswith('_test.go'):continue
 source=file.read_text()
 for method,path,access in re.findall(r'a\.route\("(GET|POST|PUT|PATCH|DELETE) ([^"]+)", "([^"]+)"',source):
  params=[{'name':name,'in':'path','required':True,'schema':s()} for name in re.findall(r'\{(\w+)\}',path)]
  if path.endswith('/{action}'):
   params[-1]['schema']['enum']=['offer','reject','edit','withdraw','confirm','decline']
  operation={'operationId':method.lower()+'_'+re.sub(r'\W+','_',path).strip('_'),'summary':f'{method} {path}','x-access':access,'responses':{'200':{'description':'Успех','content':{'application/json':{'schema':{'type':['object','array']}}}}}|{str(code):{'description':desc,'content':{'application/json':{'schema':ref('Error')}}} for code,desc in [(400,'Некорректный запрос'),(401,'Требуется вход'),(403,'Недостаточно прав / CSRF'),(404,'Не найдено'),(409,'Конфликт состояния'),(422,'Ошибка полей'),(429,'Слишком много попыток'),(500,'Ошибка сервера')]}}
  if access!='public':operation['security']=[{'session':[]}]
  if params:operation['parameters']=params
  if method not in ['GET','HEAD']:
   operation.setdefault('parameters',[]).append({'in':'header','name':'X-CSRF-Token','required':access!='public','schema':s(),'description':'Из GET /api/auth/me. Обязателен для записи при любой активной сессии, включая публичные маршруты.'})
   operation['requestBody']={'required':True,'content':{'application/json':{'schema':{'type':'object'}}}}
  paths.setdefault(path,{})[method.lower()]=operation

def body(path,method,schema):paths[path][method]['requestBody']={'required':True,'content':{'application/json':{'schema':schema}}}
body('/api/auth/register','post',obj({'email':s(format='email'),'password':s(minLength=10,maxLength=72),'name':s(minLength=2),'consent':{'const':True},'skills':array(s())},['email','password','name','consent','skills']))
body('/api/auth/login','post',obj({'email':s(format='email'),'password':s()},['email','password']))
body('/api/me/profile','put',ref('Profile'))
body('/api/teams','post',ref('TeamInput'))
body('/api/teams/{id}/applications','post',obj({'event_id':s(),'vacancy_id':s(),'message':s(minLength=1,maxLength=3000)},['event_id','vacancy_id','message']))
body('/api/applications/{id}/{action}','post',obj({'role':s(),'vacancy_id':s(),'roles':array(s()),'message':s()},()))
body('/api/teams/{id}/events','post',obj({'event_id':s(),'replace_event_id':s(),'deadline':s(format='date-time'),'openings':array(ref('Opening')),'vacancies':array(ref('RecruitmentVacancy')),'team_allowed':{'const':True}},['event_id','deadline','team_allowed']))
body('/api/teams/{id}/events/{event}','patch',obj({'deadline':s(format='date-time'),'openings':array(ref('Opening')),'vacancies':array(ref('RecruitmentVacancy'))},['deadline']))
body('/api/admin/duplicates/{id}/resolve','post',obj({'action':s(enum=['merge','distinct']),'keep_id':s()},['action']))
body('/api/admin/imports','post',obj({'source':s()}))
body('/api/admin/lab','post',obj({'source_id':s(),'scenario':s(enum=['unavailable','forbidden','rate_limited','timeout','changed_format','changed_field','invalid_event','empty','recovery'])},['source_id','scenario']))
body('/api/admin/lab/validate','post',obj({'event':ref('Event')},['event']))
schemas['Event']['properties']['is_test']={'type':'boolean','description':'Тестовое объявление доступно только в административной лаборатории; публичная публикация запрещена.'}
paths['/api/admin/events']['get']['parameters']=[{'in':'query','name':'scope','schema':s(enum=['all','catalog','test']),'description':'По умолчанию all; scope=test показывает только лабораторию.'}]
schemas['Application']['properties'].update({'vacancy_id':{'type':['string','null']},'vacancy_role':s(),'vacancy_tasks':s(),'archived':{'type':'boolean'},'can_withdraw':{'type':'boolean'},'team_url':{'type':['string','null']},'archive_reason':s()})
schemas['TeamInput']['properties']['deadline']['description']='Будущий срок, не позже известных окончания регистрации и окончания события. Проверяется при создании и изменении набора.'
paths['/api/teams/{id}/events']['post']['deprecated']=True
paths['/api/teams/{id}/events']['post']['description']='Функция отключена: возвращает 409. Для другого события создайте отдельную команду.'
paths['/api/applications/{id}/{action}']['post']['description']='offer принимает исходную вакансию без выбора роли: тело {}. Устаревшие role/vacancy_id, если переданы, обязаны совпадать с заявкой. edit меняет сообщение; withdraw разрешён только для pending/offered. Подтверждённое вступление остаётся активным до конца события. На одно место можно пригласить нескольких кандидатов: первый confirm занимает место, остальные предложения закрываются атомарно.'
paths['/api/applications/{id}']['delete']['description']='Скрывает из личного архива только собственную неактивную заявку. Техническая история и состав команды сохраняются.'
paths['/api/applications/{id}']['delete']['requestBody']['required']=False
body('/api/admin/events','post',ref('Event'))
body('/api/admin/events/{id}','patch',obj({'fields':ref('Event'),'status':s(enum=['published','hidden','archived'])},['fields','status']))
body('/api/me/account','delete',obj({'password':s()},['password']))
paths['/api/events']['get']['responses']['200']['content']['application/json']['schema']=ref('EventPage')
paths['/api/events']['get']['parameters']=[{'in':'query','name':n,'schema':s()} for n in ['q']]+[{'in':'query','name':'offset','schema':{'type':'integer','minimum':0}},{'in':'query','name':'limit','schema':{'type':'integer','minimum':1,'maximum':100,'default':24}}]
paths['/api/events']['get']['parameters'] += [{'in':'query','name':n,'schema':s(format='date'),'description':'Дата по Москве, включительно. События без известной даты исключаются.'} for n in ['from','to']] + [{'in':'query','name':'recruiting','schema':s(enum=['true']),'description':'Есть команда с доступным местом и открытым сроком набора.'},{'in':'query','name':'freshness','schema':s(enum=['fresh','stale']),'description':'Данные проверены источником за последние 48 часов / ранее.'}]
paths['/api/events']['get']['parameters'] += [{'in':'query','name':n,'style':'form','explode':True,'schema':array(s()),'description':'Любое из выбранных значений; параметр можно повторять.'} for n in ['format','tag']] + [{'in':'query','name':'sort','schema':s(enum=['registration_end','newest','prize','teams']),'description':'По умолчанию registration_end; newest — начало регистрации либо дата добавления в каталог; prize — внутри одной валюты, без выдуманного курса.'},{'in':'query','name':'currency','schema':s(enum=['USD','RUB','EUR','INR','GBP'])}]
schemas['PublicEvent']['properties'].update({'team_count':{'type':'integer'},'prize_amount':{'type':['number','null']},'prize_currency':s(),'catalog_created_at':s(format='date-time')})
schemas['Vacancy']=obj({'role':s(),**{k:{'type':'integer','minimum':0} for k in ['places','occupied','reserved','invitations','available']}},['role','places','occupied','reserved','invitations','available'])
schemas['Vacancy']['properties']['reserved'].update({'deprecated':True,'description':'Всегда 0: приглашение не резервирует вместимость.'})
schemas['RecruitmentVacancy']['properties'].update({'status':s(enum=['available','filled'],readOnly=True),'invitation_count':{'type':'integer','minimum':0,'readOnly':True}})
schemas['Similarity']=obj({'similar':{'type':'boolean'},'title_score':{'type':'number'},'reasons':array(s()),'dates':s()})
schemas['DuplicateCard']=obj({'id':s(),'comparison':ref('Similarity')})
schemas['DuplicateGroup']=obj({'id':s(),'cards':array({'allOf':[ref('Event'),ref('DuplicateCard')]}),'record_count':{'type':'integer'},'created_at':s(format='date-time')})
paths['/api/admin/duplicates']['get']['responses']['200']['content']['application/json']['schema']=array(ref('DuplicateGroup'))
paths['/api/events/{id}']['get']['responses']['200']['content']['application/json']['schema']=ref('PublicEvent')
paths['/api/event-filters']['get']['responses']['200']['content']['application/json']['schema']=obj({'tags':array(obj({'tag':s(),'count':{'type':'integer'}}))})
schemas['PublicEvent']['properties'].update({'open_team_count':{'type':'integer'},'freshness':s(enum=['fresh','stale'])})
paths['/api/me/avatar']['post']['requestBody']={'required':True,'content':{'image/png':{'schema':s(format='binary')},'image/jpeg':{'schema':s(format='binary')}}}
paths['/api/profiles/{id}/avatar']={'get':{'operationId':'get_avatar','parameters':[{'in':'path','name':'id','required':True,'schema':s()}],'responses':{'200':{'description':'Аватар, до 512 КБ','content':{'image/png':{'schema':s(format='binary')},'image/jpeg':{'schema':s(format='binary')}}},'404':{'description':'Нет аватара'}}}}
doc={'openapi':'3.1.0','info':{'title':'Meeteam Prototype API','version':'0.7.1','description':'Cookie-сессии, единый origin. Для записи требуется X-CSRF-Token при активной сессии. Пароль и session token не возвращаются в JSON. Более подробные бизнес-правила: docs/Итоговый-отчет-Meeteam.md.'},'servers':[{'url':'http://localhost:8080'}],'paths':paths,'components':{'securitySchemes':{'session':{'type':'apiKey','in':'cookie','name':'meeteam_session'}},'schemas':schemas}}
Path('docs/openapi.json').write_text(json.dumps(doc,ensure_ascii=False,indent=2)+'\n')
print(f'Exported {sum(len(v) for v in paths.values())} operations')

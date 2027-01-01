#include <open62541/client.h>
#include <open62541/client_config_default.h>
#include <open62541/client_subscriptions.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>

enum {N=2117, step=100000, batch=100};
static int frames, last[N], done, received, missing, duplicates, late, serverLate;
static UA_DateTime start, warm, maxServer, maxClient;

static void onData(UA_Client *client, UA_UInt32 subId, void *subCtx,
                   UA_UInt32 id, void *ctx, UA_DataValue *v) {
    if(!v->hasValue || !v->value.data || !v->hasSourceTimestamp ||
       !v->hasServerTimestamp || v->status) {
        fprintf(stderr,"Invalid DataValue %x\n", v->status);exit(2);
    }
    UA_DateTime now=UA_DateTime_now(), t=v->sourceTimestamp;
    if(!warm || t<warm) return;
    if(!start) start=t+step*10;
    if(t<start) return;
    if((t-start)%step) {fprintf(stderr,"Off-grid sample\n");exit(2);}
    int i=(int)(uintptr_t)ctx, k=(int)((t-start)/step);
    if(i<0 || i>=N) exit(2);
    if(last[i]>=frames) return;
    if(k<last[i]) {duplicates++;return;}
    missing+=(k<frames?k:frames)-last[i];
    last[i]=k+1;
    if(k>=frames-1) done++;
    if(k>=frames) return;
    received++;
    UA_DateTime ds=v->serverTimestamp-t, dc=now-t;
    if(ds<0 || dc<ds){fprintf(stderr,"Clock mismatch\n");exit(2);}
    if(ds>maxServer) maxServer=ds;
    if(dc>maxClient) maxClient=dc;
    if(ds>=step) serverLate++;
    if(dc>=step) late++;
}

int main(int argc,char **argv) {
    if(argc!=4 || (frames=atoi(argv[2]))<1 || frames>100000) return 2;
    UA_Client *c=UA_Client_new();
    UA_ClientConfig *cfg=UA_Client_getConfig(c);
    UA_ClientConfig_setDefault(cfg);
    cfg->outStandingPublishRequests=4;
    if(UA_Client_connect(c,argv[1]))return 2;
    UA_CreateSubscriptionRequest req=UA_CreateSubscriptionRequest_default();
    req.requestedPublishingInterval=10;req.maxNotificationsPerPublish=20000;
    UA_CreateSubscriptionResponse sub=UA_Client_Subscriptions_create(c,req,NULL,NULL,NULL);
    if(sub.responseHeader.serviceResult || sub.revisedPublishingInterval!=10)return 2;
    UA_DataChangeFilter filter={.trigger=UA_DATACHANGETRIGGER_STATUSVALUETIMESTAMP};
    for(int i=0;i<N;) {
        char buf[batch][2048];
        UA_MonitoredItemCreateRequest items[batch];
        UA_Client_DataChangeNotificationCallback cb[batch];
        void *ctx[batch];
        int size=N-i>batch?batch:N-i;
        for(int j=0;j<size;j++,i++) {
            if(!fgets(buf[j],sizeof buf[j],stdin))return 2;
            buf[j][strcspn(buf[j],"\r\n")]=0;
            items[j]=UA_MonitoredItemCreateRequest_default(UA_NODEID_STRING(atoi(argv[3]),buf[j]));
            UA_MonitoringParameters *p=&items[j].requestedParameters;
            p->samplingInterval=10;p->queueSize=64;p->discardOldest=true;
            UA_ExtensionObject_setValueNoDelete(&p->filter,&filter,&UA_TYPES[UA_TYPES_DATACHANGEFILTER]);
            ctx[j]=(void*)(uintptr_t)i;cb[j]=onData;
        }
        UA_CreateMonitoredItemsRequest r={.subscriptionId=sub.subscriptionId,
            .timestampsToReturn=UA_TIMESTAMPSTORETURN_BOTH,.itemsToCreateSize=size,.itemsToCreate=items};
        UA_CreateMonitoredItemsResponse resp=UA_Client_MonitoredItems_createDataChanges(c,r,ctx,cb,NULL);
        if(resp.resultsSize!=size)return 2;
        for(int j=0;j<size;j++)if(resp.results[j].statusCode || resp.results[j].revisedSamplingInterval!=10)return 2;
        UA_CreateMonitoredItemsResponse_clear(&resp);
    }
    warm=UA_DateTime_now()+step*50;
    while(done<N && UA_DateTime_now()<warm+step*(frames+500))
        if(UA_Client_run_iterate(c,2))return 2;
    printf("open62541 nodes=%d frames=%d received=%d missing=%d duplicate=%d serverLate=%d serverMax=%.4fms clientLate=%d clientMax=%.4fms done=%d\n",
        N,frames,received,missing,duplicates,serverLate,maxServer/10000.,late,maxClient/10000.,done);
    UA_Client_delete(c);
    return received!=N*frames || missing || duplicates || late || serverLate || done!=N;
}

